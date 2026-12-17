package conversation

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"aster-support/internal/knowledge"
	"aster-support/internal/platform/ai"
	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/cache"
	"aster-support/internal/platform/config"
	"aster-support/internal/platform/realtime"
)

// FAQRetriever is the public query surface the conversation module needs from
// the knowledge module. It avoids any dependency on retrieval internals.
type FAQRetriever interface {
	Search(ctx context.Context, query, intent string, limit int) ([]knowledge.Hit, error)
	MinScore() float64
	TopK() int
	EmbedderName() string
}

type Service struct {
	cfg       *config.Config
	repo      *Repository
	cache     *cache.Cache
	retriever FAQRetriever
	llm       ai.LLM
	embedder  ai.Embedder
	demo      *ai.DemoEngine
	hub       *realtime.Hub
}

func New(cfg *config.Config, repo *Repository, c *cache.Cache, ret FAQRetriever, llm ai.LLM, emb ai.Embedder, hub *realtime.Hub) *Service {
	return &Service{
		cfg: cfg, repo: repo, cache: c, retriever: ret, llm: llm, embedder: emb, demo: ai.NewDemoEngine(),
		hub: hub,
	}
}

// Hub exposes the realtime event hub so HTTP handlers can stream updates.
func (s *Service) Hub() *realtime.Hub { return s.hub }

func (s *Service) publishConv(convID string, ev realtime.Event) {
	if s.hub == nil {
		return
	}
	if ev.ConversationID == "" {
		ev.ConversationID = convID
	}
	s.hub.Publish(realtime.ConversationTopic(convID), ev)
}

func (s *Service) publishAdmin(convID string) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(realtime.TopicAdmin, realtime.Event{Type: realtime.EventTickets, ConversationID: convID})
}

// notifyConversation fans a conversation-level change (handoff, resolve,
// rating) out to the customer's stream and to the admin queue.
func (s *Service) notifyConversation(convID string) {
	s.publishConv(convID, realtime.Event{Type: realtime.EventConversation})
	s.publishAdmin(convID)
}

type ChatResult struct {
	Conversation  ConversationDetail `json:"conversation"`
	Handoff       bool               `json:"handoff"`
	HandoffReason string             `json:"handoff_reason,omitempty"`
	Engine        string             `json:"engine"`
}

type Meta struct {
	AppName        string  `json:"app_name"`
	LLMMode        string  `json:"llm_mode"`
	LLMModel       string  `json:"llm_model,omitempty"`
	EmbeddingMode  string  `json:"embedding_mode"`
	EmbeddingModel string  `json:"embedding_model,omitempty"`
	EmbeddingDim   int     `json:"embedding_dim"`
	TopK           int     `json:"retrieval_top_k"`
	MinScore       float64 `json:"retrieval_min_score"`
	DemoData       bool    `json:"demo_data"`
}

func (s *Service) Meta() Meta {
	m := Meta{
		AppName:       "Aster 智能客服",
		LLMMode:       s.llm.Name(),
		EmbeddingMode: s.retriever.EmbedderName(),
		EmbeddingDim:  s.embedder.Dim(),
		TopK:          s.retriever.TopK(),
		MinScore:      s.retriever.MinScore(),
		DemoData:      s.cfg.SeedDemo,
	}
	if strings.HasPrefix(s.llm.Name(), "openai:") {
		m.LLMModel = strings.TrimPrefix(s.llm.Name(), "openai:")
	}
	if strings.HasPrefix(s.retriever.EmbedderName(), "openai:") {
		m.EmbeddingModel = strings.TrimPrefix(s.retriever.EmbedderName(), "openai:")
	}
	return m
}

func (s *Service) Retriever() FAQRetriever { return s.retriever }
func (s *Service) Store() *Repository      { return s.repo }
func (s *Service) Cache() *cache.Cache     { return s.cache }
func (s *Service) Config() *config.Config  { return s.cfg }

const (
	handoffOutOfScope   = "out_of_scope"
	handoffInsufficient = "llm_insufficient"
	handoffLowConf      = "low_confidence"
	handoffUserRequest  = "user_requested"
	handoffUnavailable  = "llm_unavailable"
)

func handoffMessage(reason string) string {
	switch reason {
	case handoffOutOfScope:
		return "抱歉，这个问题超出了我的知识库范围，我暂时无法给出可靠回答。已为您转接人工客服，本次对话的完整上下文会一并同步给人工客服，请稍候。"
	case handoffUserRequest:
		return "好的，正在为您转接人工客服，本次对话的完整上下文已同步，请稍候。"
	case handoffUnavailable:
		return "抱歉，智能助手暂时无法连接。已为您转接人工客服并同步完整对话上下文，请稍候。"
	case handoffLowConf:
		return "抱歉，我暂时无法确认这个问题的准确答案。已为您转接人工客服进一步核实，完整对话上下文已同步，请稍候。"
	default:
		return "抱歉，知识库中的信息不足以准确回答这个问题。已为您转接人工客服，完整对话上下文已同步，请稍候。"
	}
}

// Chat is the core multi-turn orchestration entry point.
func (s *Service) Chat(ctx context.Context, userID, convID, rawContent string) (*ChatResult, error) {
	startedAt := time.Now()
	content := strings.TrimSpace(rawContent)
	if content == "" {
		return nil, &apperr.ValidationError{Msg: "消息内容不能为空"}
	}
	if utf8.RuneCountInString(content) > 2000 {
		return nil, &apperr.ValidationError{Msg: "单条消息不能超过 2000 个字符"}
	}

	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	if conv.UserID != userID {
		return nil, &apperr.ForbiddenError{}
	}

	// Rate limiting is enforced per user via Redis.
	if s.cache != nil {
		allowed, _, retryAfter, rlErr := s.cache.RateLimit(ctx, "aster:ratelimit:chat:"+userID, s.cfg.ChatRateLimit, s.cfg.ChatRateWindow)
		if rlErr != nil {
			log.Printf("[chat] redis rate limit unavailable, failing open: %v", rlErr)
		} else if !allowed {
			return nil, &apperr.RateLimitError{RetryAfter: retryAfter}
		}
	}

	// The lock must outlive the slowest possible request: intent classification
	// (20s) + retrieval + the configurable LLM timeout, plus a safety margin.
	lockTTL := s.cfg.LLMTimeout + 60*time.Second
	if lockTTL < 90*time.Second {
		lockTTL = 90 * time.Second
	}
	lock, ok, lockErr := s.cache.AcquireLock(ctx, "aster:lock:conv:"+convID, lockTTL)
	if lockErr != nil {
		log.Printf("[chat] redis lock unavailable, continuing without lock: %v", lockErr)
	}
	if lockErr == nil && !ok {
		return nil, &apperr.BusyError{}
	}
	defer lock.Release(context.WithoutCancel(ctx))

	persistCtx := context.WithoutCancel(ctx)

	// Human mode: the AI stays silent; the message goes straight to the human queue.
	if conv.Status == "handoff_pending" || conv.Status == "human" {
		if _, err := s.repo.InsertMessage(persistCtx, NewMessage{ConversationID: convID, Role: "user", Content: content}); err != nil {
			return nil, err
		}
		// Push to the agent console immediately instead of waiting for its poll tick.
		s.publishAdmin(convID)
		detail, err := s.repo.GetConversationDetail(ctx, convID)
		if err != nil {
			return nil, err
		}
		log.Printf("[chat] conv=%s mode=human total=%dms", convID, time.Since(startedAt).Milliseconds())
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: strVal(detail.HandoffReason), Engine: s.llm.Name()}, nil
	}

	// A finished conversation reopens when the customer asks a new question.
	if conv.Status == "resolved" {
		if err := s.repo.ReopenIfResolved(ctx, convID); err != nil {
			return nil, err
		}
	}

	history, err := s.repo.ListRecentAIContext(ctx, convID, s.cfg.ContextMessages)
	if err != nil {
		return nil, err
	}
	aiHistory := toAIHistory(history, s.cfg.ContextMessages)

	userMsg, err := s.repo.InsertMessage(persistCtx, NewMessage{ConversationID: convID, Role: "user", Content: content})
	if err != nil {
		return nil, err
	}

	// 1) Intent recognition (with conversation history for follow-up understanding).
	// Strong, self-contained messages skip the model call entirely.
	s.publishConv(convID, realtime.Event{Type: realtime.EventStage, Stage: "classify"})
	classifyStart := time.Now()
	intentRes, fastIntent, classifyErr := s.classify(ctx, aiHistory, content)
	classifyDur := time.Since(classifyStart)
	if classifyErr != nil {
		log.Printf("[chat] intent classification failed, using heuristic fallback: %v", classifyErr)
		intentRes, _ = s.demo.ClassifyIntent(ctx, aiHistory, content)
	}
	if !ai.ValidIntent(intentRes.Intent) {
		intentRes.Intent = ai.IntentOther
	}
	intentRes.Confidence = ai.Clamp01(intentRes.Confidence)
	if strings.TrimSpace(intentRes.SearchQuery) == "" {
		intentRes.SearchQuery = content
	}
	// One round trip persists the message analysis, conversation intent and title.
	if err := s.repo.ApplyMessageAnalysis(persistCtx, userMsg.ID, convID, intentRes.Intent, intentRes.Confidence, titleFromText(content)); err != nil {
		log.Printf("[chat] apply message analysis: %v", err)
	}

	// 2) Explicit human request.
	if wantsHuman(content) {
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffUserRequest, handoffMessage(handoffUserRequest), []RetrievalRef{}); err != nil {
			return nil, err
		}
		s.notifyConversation(convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: handoffUserRequest, Engine: s.llm.Name()}, nil
	}

	// 3) Hybrid retrieval against the FAQ knowledge base.
	s.publishConv(convID, realtime.Event{Type: realtime.EventStage, Stage: "retrieving"})
	searchStart := time.Now()
	hits, retErr := s.retriever.Search(ctx, intentRes.SearchQuery, intentRes.Intent, s.retriever.TopK())
	searchDur := time.Since(searchStart)
	if retErr != nil {
		log.Printf("[chat] retrieval failed: %v", retErr)
		hits = nil
	}
	allRefs := hitsToRefs(hits)
	validHits := validRetrievalHits(hits, s.retriever.MinScore())
	if len(validHits) == 0 && strings.TrimSpace(intentRes.SearchQuery) != content {
		fallbackStart := time.Now()
		fallbackHits, fallbackErr := s.retriever.Search(ctx, content, intentRes.Intent, s.retriever.TopK())
		if fallbackErr != nil {
			log.Printf("[chat] fallback retrieval failed: %v", fallbackErr)
		} else if fallbackValid := validRetrievalHits(fallbackHits, s.retriever.MinScore()); len(fallbackValid) > 0 {
			log.Printf("[chat] rewritten query missed; original message recovered %d hit(s) in %dms", len(fallbackValid), time.Since(fallbackStart).Milliseconds())
			hits = fallbackHits
			allRefs = hitsToRefs(hits)
			validHits = fallbackValid
			searchDur += time.Since(fallbackStart)
		}
	}

	if len(validHits) == 0 {
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffOutOfScope, handoffMessage(handoffOutOfScope), allRefs); err != nil {
			return nil, err
		}
		s.notifyConversation(convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: handoffOutOfScope, Engine: s.llm.Name()}, nil
	}

	// 4) Grounded answer generation with conversation history + retrieved FAQs.
	faqCtx := make([]ai.FAQContext, 0, len(validHits))
	for _, h := range validHits {
		faqCtx = append(faqCtx, ai.FAQContext{ID: h.FAQ.ID, Question: h.FAQ.Question, Answer: h.FAQ.Answer, Category: h.FAQ.Category})
	}
	s.publishConv(convID, realtime.Event{Type: realtime.EventStage, Stage: "answering"})
	answerStart := time.Now()
	answerReq := ai.AnswerRequest{
		Question:            content,
		SearchQuery:         intentRes.SearchQuery,
		Intent:              intentRes.Intent,
		History:             aiHistory,
		FAQs:                faqCtx,
		ConfidenceThreshold: s.cfg.HandoffConfidenceThreshold,
	}
	var emitter *deltaEmitter
	if s.cfg.StreamAnswer && s.hub != nil {
		emitter = newDeltaEmitter(s.hub, convID)
		answerReq.OnDelta = emitter.Add
	}
	llmCtx, cancel := context.WithTimeout(ctx, s.cfg.LLMTimeout)
	answer, answerErr := s.llm.Answer(llmCtx, answerReq)
	cancel()
	ttftMs := int64(-1)
	if emitter != nil {
		// Flush whatever is left before the final message event is published.
		emitter.Flush()
		if d := emitter.TimeToFirst(); d >= 0 {
			ttftMs = d.Milliseconds()
		}
	}
	answerDur := time.Since(answerStart)
	if answerErr != nil {
		log.Printf("[chat] answer generation failed (engine=%s): %v", s.llm.Name(), answerErr)
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffUnavailable, handoffMessage(handoffUnavailable), allRefs); err != nil {
			return nil, err
		}
		s.notifyConversation(convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: handoffUnavailable, Engine: s.llm.Name()}, nil
	}

	latency := int(time.Since(userMsg.CreatedAt).Milliseconds())
	if latency < 0 {
		latency = 0
	}

	grounded := answer.Grounded && !answer.NeedHuman && strings.TrimSpace(answer.Answer) != ""
	if grounded && answer.Confidence < s.cfg.HandoffConfidenceThreshold {
		grounded = false
	}
	if !grounded {
		reason := handoffInsufficient
		if answer.Grounded && !answer.NeedHuman {
			reason = handoffLowConf
		}
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, reason, handoffMessage(reason), allRefs); err != nil {
			return nil, err
		}
		s.notifyConversation(convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: reason, Engine: s.llm.Name()}, nil
	}

	cited := selectCited(validHits, answer.CitedFAQIDs)
	if _, err := s.repo.InsertAssistantReply(persistCtx, NewMessage{
		ConversationID: convID,
		Role:           "assistant",
		Content:        strings.TrimSpace(answer.Answer),
		Retrieval:      cited,
		LatencyMs:      latency,
	}); err != nil {
		return nil, err
	}
	s.publishConv(convID, realtime.Event{Type: realtime.EventMessage, Role: "assistant"})
	detail, err := s.repo.GetConversationDetail(persistCtx, convID)
	if err != nil {
		return nil, err
	}
	log.Printf("[chat] conv=%s intent=%s fast_intent=%v classify=%dms search=%dms answer=%dms ttft=%dms total=%dms",
		convID, intentRes.Intent, fastIntent, classifyDur.Milliseconds(), searchDur.Milliseconds(), answerDur.Milliseconds(), ttftMs, time.Since(startedAt).Milliseconds())
	return &ChatResult{Conversation: detail, Handoff: false, Engine: s.llm.Name()}, nil
}

// classify resolves the user's intent. When INTENT_FAST_PATH is enabled and the
// message carries strong, self-contained keyword evidence, the deterministic
// heuristic answers immediately, removing one model round trip from the reply
// critical path; ambiguous and follow-up messages still go to the LLM.
func (s *Service) classify(ctx context.Context, history []ai.Message, text string) (ai.IntentResult, bool, error) {
	if s.cfg.IntentFastPath {
		if res, ok := s.demo.FastClassify(history, text); ok {
			return res, true, nil
		}
	}
	cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	res, err := s.llm.ClassifyIntent(cctx, history, text)
	// The demo engine is used as a heuristic classifier only when the LLM is not
	// available; answer generation still fails over to a human handoff.
	return res, false, err
}

func toAIHistory(msgs []Message, max int) []ai.Message {
	out := make([]ai.Message, 0, len(msgs))
	for _, m := range msgs {
		if m.Role != "user" && m.Role != "assistant" && m.Role != "agent" {
			continue
		}
		// Handoff boilerplate is not useful context for the model.
		if m.Handoff {
			continue
		}
		out = append(out, ai.Message{Role: m.Role, Content: m.Content})
	}
	if len(out) > max {
		out = out[len(out)-max:]
	}
	return out
}

func hitsToRefs(hits []knowledge.Hit) []RetrievalRef {
	refs := make([]RetrievalRef, 0, len(hits))
	for _, h := range hits {
		refs = append(refs, RetrievalRef{
			FAQID:    h.FAQ.ID,
			Question: h.FAQ.Question,
			Score:    h.Score,
			Category: h.FAQ.Category,
		})
	}
	return refs
}

func selectCited(hits []knowledge.Hit, citedIDs []string) []RetrievalRef {
	want := make(map[string]bool, len(citedIDs))
	for _, id := range citedIDs {
		want[id] = true
	}
	out := make([]RetrievalRef, 0, len(hits))
	for _, h := range hits {
		if want[h.FAQ.ID] {
			out = append(out, RetrievalRef{FAQID: h.FAQ.ID, Question: h.FAQ.Question, Score: h.Score, Category: h.FAQ.Category})
		}
	}
	if len(out) == 0 {
		for i, h := range hits {
			if i >= 2 {
				break
			}
			out = append(out, RetrievalRef{FAQID: h.FAQ.ID, Question: h.FAQ.Question, Score: h.Score, Category: h.FAQ.Category})
		}
	}
	return out
}

func titleFromText(text string) string {
	clean := strings.Join(strings.Fields(text), " ")
	r := []rune(clean)
	if len(r) > 24 {
		return string(r[:24]) + "…"
	}
	if len(r) == 0 {
		return "新对话"
	}
	return clean
}

// wantsHuman detects explicit requests for a human agent while avoiding
// informational questions such as "人工客服几点上班".
func wantsHuman(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	clean := strings.Trim(lower, "。！？!?.,，~～ ")
	if clean == "人工" || clean == "人工客服" || clean == "转人工" || clean == "找人工" || clean == "真人客服" {
		return true
	}
	informational := strings.Contains(lower, "几点") || strings.Contains(lower, "上班") || strings.Contains(lower, "时间") ||
		strings.Contains(lower, "电话") || strings.Contains(lower, "服务") && !strings.Contains(lower, "人工服务")
	if informational {
		return false
	}
	for _, p := range []string{"转人工", "找人工", "要人工", "接人工", "我要人工", "帮我转", "人工客服在吗", "联系人工", "真人客服", "人工服务"} {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

func strVal(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Handoff lets the customer explicitly request a human agent from the UI.
func (s *Service) Handoff(ctx context.Context, userID, convID string) (*ChatResult, error) {
	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		return nil, err
	}
	if conv.UserID != userID {
		return nil, &apperr.ForbiddenError{}
	}
	switch conv.Status {
	case "handoff_pending", "human":
		detail, err := s.repo.GetConversationDetail(ctx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: strVal(detail.HandoffReason)}, nil
	case "resolved":
		return nil, &apperr.ValidationError{Msg: "会话已结束，请发送新消息后再转人工"}
	}
	hasService, err := s.hasServiceReply(ctx, convID)
	if err != nil {
		return nil, err
	}
	if !hasService {
		return nil, &apperr.ValidationError{Msg: "请先描述您的问题，再转接人工客服"}
	}
	if _, _, err := s.repo.MarkHandoff(ctx, convID, userID, handoffUserRequest, handoffMessage(handoffUserRequest), []RetrievalRef{}); err != nil {
		return nil, err
	}
	s.notifyConversation(convID)
	detail, err := s.repo.GetConversationDetail(ctx, convID)
	if err != nil {
		return nil, err
	}
	return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: handoffUserRequest}, nil
}

func (s *Service) hasServiceReply(ctx context.Context, convID string) (bool, error) {
	return s.repo.HasServiceReply(ctx, convID)
}

func validRetrievalHits(hits []knowledge.Hit, minScore float64) []knowledge.Hit {
	out := make([]knowledge.Hit, 0, len(hits))
	for _, h := range hits {
		if h.Score >= minScore {
			out = append(out, h)
		}
	}
	return out
}

// GetConversationForUser returns full history after an ownership check.
func (s *Service) GetConversationForUser(ctx context.Context, userID, convID string) (ConversationDetail, error) {
	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if conv.UserID != userID {
		return ConversationDetail{}, &apperr.ForbiddenError{}
	}
	detail, err := s.repo.GetConversationDetail(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if s.cache != nil && (detail.Status == "handoff_pending" || detail.Status == "human") {
		s.cache.PresenceHeartbeat(ctx, convID)
	}
	return detail, nil
}

func (s *Service) ResolveByUser(ctx context.Context, userID, convID string) (ConversationDetail, error) {
	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if conv.UserID != userID {
		return ConversationDetail{}, &apperr.ForbiddenError{}
	}
	err = s.repo.ResolveConversationByUser(ctx, convID, "您已结束本次会话。感谢您的咨询，欢迎为本次服务评分。")
	if errors.Is(err, apperr.ErrConflict) {
		return ConversationDetail{}, &apperr.ValidationError{Msg: "会话已经结束"}
	}
	if err != nil {
		return ConversationDetail{}, err
	}
	s.notifyConversation(convID)
	return s.repo.GetConversationDetail(ctx, convID)
}

func (s *Service) RateConversation(ctx context.Context, userID, convID string, score int, comment string) (ConversationDetail, error) {
	if score < 1 || score > 5 {
		return ConversationDetail{}, &apperr.ValidationError{Msg: "评分必须在 1–5 星之间"}
	}
	comment = strings.TrimSpace(comment)
	if utf8.RuneCountInString(comment) > 500 {
		return ConversationDetail{}, &apperr.ValidationError{Msg: "评价内容不能超过 500 个字符"}
	}
	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if conv.UserID != userID {
		return ConversationDetail{}, &apperr.ForbiddenError{}
	}
	hasService, err := s.hasServiceReply(ctx, convID)
	if err != nil {
		return ConversationDetail{}, err
	}
	if !hasService {
		return ConversationDetail{}, &apperr.ValidationError{Msg: "暂无可评价的服务记录"}
	}
	if _, err := s.repo.UpsertRating(ctx, convID, userID, score, comment); err != nil {
		return ConversationDetail{}, err
	}
	s.notifyConversation(convID)
	return s.repo.GetConversationDetail(ctx, convID)
}
