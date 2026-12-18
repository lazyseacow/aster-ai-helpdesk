package conversation

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/knowledge"
	"aster-ai-helpdesk/internal/platform/ai"
	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/config"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/observability"
	"aster-ai-helpdesk/internal/platform/realtime"
	"aster-ai-helpdesk/internal/profile"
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
	profiles  ProfileProvider
}

// ProfileProvider is the narrow surface conversation needs from the profile
// module: the active brand, assistant identity, scope and configurable intents.
type ProfileProvider interface {
	Get(ctx context.Context) (profile.Profile, error)
}

func (s *Service) SetProfileProvider(p ProfileProvider) { s.profiles = p }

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

func (s *Service) publishAdmin(ctx context.Context, convID string) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(realtime.AdminTopic(database.WorkspaceID(ctx)), realtime.Event{Type: realtime.EventTickets, ConversationID: convID})
}

// notifyConversation fans a conversation-level change (handoff, resolve,
// rating) out to the customer's stream and to the admin queue.
func (s *Service) notifyConversation(ctx context.Context, convID string) {
	s.publishConv(convID, realtime.Event{Type: realtime.EventConversation})
	s.publishAdmin(ctx, convID)
}

type ChatResult struct {
	Conversation  ConversationDetail `json:"conversation"`
	Handoff       bool               `json:"handoff"`
	HandoffReason string             `json:"handoff_reason,omitempty"`
	Engine        string             `json:"engine"`
}

type Meta struct {
	AppName        string                `json:"app_name"`
	LLMMode        string                `json:"llm_mode"`
	LLMModel       string                `json:"llm_model,omitempty"`
	EmbeddingMode  string                `json:"embedding_mode"`
	EmbeddingModel string                `json:"embedding_model,omitempty"`
	EmbeddingDim   int                   `json:"embedding_dim"`
	TopK           int                   `json:"retrieval_top_k"`
	MinScore       float64               `json:"retrieval_min_score"`
	DemoData       bool                  `json:"demo_data"`
	Profile        profile.PublicProfile `json:"profile"`
}

func (s *Service) Meta(ctx context.Context) Meta {
	m := Meta{
		AppName:       "Aster AI Helpdesk",
		LLMMode:       s.llm.Name(),
		EmbeddingMode: s.retriever.EmbedderName(),
		EmbeddingDim:  s.embedder.Dim(),
		TopK:          s.retriever.TopK(),
		MinScore:      s.retriever.MinScore(),
		DemoData:      s.cfg.SeedDemo,
	}
	if s.profiles != nil {
		if p, err := s.profiles.Get(ctx); err == nil {
			m.Profile = p.Public()
			if p.BrandName != "" {
				m.AppName = p.BrandName
			}
		}
	}
	if len(m.Profile.Intents) == 0 {
		p := profile.Default()
		m.Profile = p.Public()
		if p.BrandName != "" {
			m.AppName = p.BrandName
		}
	}
	if strings.HasPrefix(s.llm.Name(), "openai:") {
		m.LLMModel = strings.TrimPrefix(s.llm.Name(), "openai:")
	}
	if strings.HasPrefix(s.retriever.EmbedderName(), "openai:") {
		m.EmbeddingModel = strings.TrimPrefix(s.retriever.EmbedderName(), "openai:")
	}
	return m
}

func (s *Service) businessProfile(ctx context.Context) ai.BusinessProfile {
	p := profile.Default()
	if s.profiles != nil {
		if loaded, err := s.profiles.Get(ctx); err == nil {
			p = loaded
		} else {
			log.Printf("[chat] load service profile failed, using generic default: %v", err)
		}
	}
	return toAIBusinessProfile(p)
}

func toAIBusinessProfile(p profile.Profile) ai.BusinessProfile {
	out := ai.BusinessProfile{
		BrandName: p.BrandName, AssistantName: p.AssistantName,
		ServiceScope: p.ServiceScope, SystemGuidance: p.SystemGuidance,
	}
	for _, d := range p.Intents {
		out.Intents = append(out.Intents, ai.IntentDef{Key: d.Key, Label: d.Label, Description: d.Description, Keywords: d.Keywords})
	}
	if len(out.Intents) == 0 {
		return ai.DefaultBusinessProfile()
	}
	return out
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
	handoffCitation     = "citation_invalid"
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
	case handoffCitation:
		return "抱歉，这次回答未能提供有效的知识来源，我不会展示未经验证的内容。已为您转接人工客服进一步确认，完整对话上下文已同步，请稍候。"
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
		s.publishAdmin(persistCtx, convID)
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
	aiProfile := s.businessProfile(ctx)
	s.publishConv(convID, realtime.Event{Type: realtime.EventStage, Stage: "classify"})
	classifyStart := time.Now()
	intentRes, fastIntent, classifyErr := s.classify(ai.WithBusinessProfile(ctx, aiProfile), aiHistory, content)
	classifyDur := time.Since(classifyStart)
	classifyOutcome := "ok"
	if classifyErr != nil {
		classifyOutcome = "error"
		observability.LLM(s.llm.Name(), "classify", "error")
		log.Printf("[chat] intent classification failed, using heuristic fallback: %v", classifyErr)
		intentRes, _ = s.demo.ClassifyIntent(ai.WithBusinessProfile(ctx, aiProfile), aiHistory, content)
	} else if !fastIntent {
		observability.LLM(s.llm.Name(), "classify", "ok")
	} else {
		classifyOutcome = "fast"
	}
	observability.Stage("classify", classifyDur, classifyOutcome)
	s.recordModelUsage(s.llm.Name(), "classify", intentRes.Usage)
	intentRes.Intent = ai.ResolveIntent(intentRes.Intent, aiProfile)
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
		telemetry := s.buildMessageTelemetry(intentRes.Usage, nil, StageTimings{ClassifyMs: classifyDur.Milliseconds()})
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffUserRequest, handoffMessage(handoffUserRequest), []RetrievalRef{}, telemetry); err != nil {
			return nil, err
		}
		s.notifyConversation(ctx, convID)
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
	retrievalOutcome := "miss"
	if retErr != nil {
		retrievalOutcome = "error"
	}
	if len(validHits) > 0 {
		retrievalOutcome = "ok"
	}
	observability.Stage("retrieval", searchDur, retrievalOutcome)

	if len(validHits) == 0 {
		telemetry := s.buildMessageTelemetry(intentRes.Usage, nil, StageTimings{
			ClassifyMs: classifyDur.Milliseconds(), RetrievalMs: searchDur.Milliseconds(),
		})
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffOutOfScope, handoffMessage(handoffOutOfScope), allRefs, telemetry); err != nil {
			return nil, err
		}
		s.notifyConversation(ctx, convID)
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
		Profile:             aiProfile,
	}
	for _, h := range validHits {
		answerReq.AllowedFAQIDs = append(answerReq.AllowedFAQIDs, h.FAQ.ID)
	}
	var emitter *deltaEmitter
	if s.cfg.StreamAnswer && s.hub != nil {
		emitter = newDeltaEmitter(s.hub, convID)
		answerReq.OnDelta = emitter.Add
	}
	llmCtx, cancel := context.WithTimeout(ctx, s.cfg.LLMTimeout)
	answer, answerErr := s.llm.Answer(llmCtx, answerReq)
	cancel()
	if answerErr != nil {
		observability.LLM(s.llm.Name(), "answer", "error")
	} else {
		observability.LLM(s.llm.Name(), "answer", "ok")
	}
	ttftMs := int64(-1)
	if emitter != nil {
		// Flush whatever is left before the final message event is published.
		emitter.Flush()
		if d := emitter.TimeToFirst(); d >= 0 {
			ttftMs = d.Milliseconds()
		}
	}
	answerDur := time.Since(answerStart)
	answerOutcome := "ok"
	if answerErr != nil {
		answerOutcome = "error"
	}
	observability.Stage("answer", answerDur, answerOutcome)
	if ttftMs >= 0 {
		observability.Stage("first_token", time.Duration(ttftMs)*time.Millisecond, "ok")
	}
	if answerErr != nil {
		log.Printf("[chat] answer generation failed (engine=%s): %v", s.llm.Name(), answerErr)
		telemetry := s.buildMessageTelemetry(intentRes.Usage, nil, StageTimings{
			ClassifyMs: classifyDur.Milliseconds(), RetrievalMs: searchDur.Milliseconds(),
			AnswerMs: answerDur.Milliseconds(), FirstTokenMs: maxInt64(ttftMs, 0),
		})
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, handoffUnavailable, handoffMessage(handoffUnavailable), allRefs, telemetry); err != nil {
			return nil, err
		}
		s.notifyConversation(ctx, convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: handoffUnavailable, Engine: s.llm.Name()}, nil
	}
	s.recordModelUsage(s.llm.Name(), "answer", answer.Usage)

	latency := int(time.Since(userMsg.CreatedAt).Milliseconds())
	if latency < 0 {
		latency = 0
	}

	timings := StageTimings{
		ClassifyMs: classifyDur.Milliseconds(), RetrievalMs: searchDur.Milliseconds(),
		AnswerMs: answerDur.Milliseconds(), FirstTokenMs: maxInt64(ttftMs, 0),
	}
	finalTelemetry := s.buildMessageTelemetry(intentRes.Usage, &answer, timings)
	grounded, reason, cited := verifyGroundedAnswer(answer, validHits, s.cfg.HandoffConfidenceThreshold)
	if !grounded {
		if _, _, err := s.repo.MarkHandoff(persistCtx, convID, userID, reason, handoffMessage(reason), allRefs, finalTelemetry); err != nil {
			return nil, err
		}
		s.notifyConversation(ctx, convID)
		detail, err := s.repo.GetConversationDetail(persistCtx, convID)
		if err != nil {
			return nil, err
		}
		return &ChatResult{Conversation: detail, Handoff: true, HandoffReason: reason, Engine: s.llm.Name()}, nil
	}

	if _, err := s.repo.InsertAssistantReply(persistCtx, NewMessage{
		ConversationID: convID,
		Role:           "assistant",
		Content:        strings.TrimSpace(answer.Answer),
		Retrieval:      cited,
		LatencyMs:      latency,
		Telemetry:      finalTelemetry,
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

func (s *Service) recordModelUsage(engine, operation string, usage ai.Usage) {
	if usage.PromptTokens <= 0 && usage.CompletionTokens <= 0 {
		return
	}
	priceIn, priceOut := 0.0, 0.0
	if s.cfg != nil {
		priceIn = s.cfg.LLMInputPricePerMillion
		priceOut = s.cfg.LLMOutputPricePerMillion
	}
	cost := float64(usage.PromptTokens)/1_000_000*priceIn + float64(usage.CompletionTokens)/1_000_000*priceOut
	observability.LLMTokens(engine, operation, usage.PromptTokens, usage.CompletionTokens, cost)
}

func maxInt64(v, floor int64) int64 {
	if v < floor {
		return floor
	}
	return v
}

func (s *Service) buildMessageTelemetry(intentUsage ai.Usage, answer *ai.AnswerResult, timings StageTimings) MessageTelemetry {
	total := ai.Usage{PromptTokens: intentUsage.PromptTokens, CompletionTokens: intentUsage.CompletionTokens}
	if answer != nil {
		total.PromptTokens += answer.Usage.PromptTokens
		total.CompletionTokens += answer.Usage.CompletionTokens
	}
	priceIn, priceOut := 0.0, 0.0
	if s.cfg != nil {
		priceIn = s.cfg.LLMInputPricePerMillion
		priceOut = s.cfg.LLMOutputPricePerMillion
	}
	cost := float64(total.PromptTokens)/1_000_000*priceIn + float64(total.CompletionTokens)/1_000_000*priceOut
	return MessageTelemetry{
		PromptTokens:     total.PromptTokens,
		CompletionTokens: total.CompletionTokens,
		TotalTokens:      total.PromptTokens + total.CompletionTokens,
		EstimatedCostUSD: cost,
		Model:            s.llm.Name(),
		StageTimings:     &timings,
	}
}

// classify resolves the user's intent. When INTENT_FAST_PATH is enabled and the
// message carries strong, self-contained keyword evidence, the deterministic
// heuristic answers immediately, removing one model round trip from the reply
// critical path; ambiguous and follow-up messages still go to the LLM.
func (s *Service) classify(ctx context.Context, history []ai.Message, text string) (ai.IntentResult, bool, error) {
	profileForCall := ai.BusinessProfileFromContext(ctx)
	if s.cfg.IntentFastPath {
		if res, ok := s.demo.FastClassifyWithProfile(history, text, profileForCall); ok {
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
		refs = append(refs, faqHitToRef(h))
	}
	return refs
}

func faqHitToRef(h knowledge.Hit) RetrievalRef {
	return RetrievalRef{FAQID: h.FAQ.ID, Question: h.FAQ.Question, Score: h.Score,
		Category: h.FAQ.Category, Version: h.FAQ.Version, AnswerExcerpt: citationExcerpt(h.FAQ.Answer),
		DocumentID: h.FAQ.DocumentID, ChunkID: h.FAQ.ChunkID, SourceTitle: h.FAQ.SourceTitle, SourceURL: h.FAQ.SourceURL}
}

// citationExcerpt keeps a verbatim (whitespace-normalized) prefix of the
// published answer so the UI can show exactly which evidence was available,
// even after the FAQ is edited or rolled back later.
func citationExcerpt(answer string) string {
	clean := strings.Join(strings.Fields(answer), " ")
	r := []rune(clean)
	if len(r) > 280 {
		return string(r[:280]) + "…"
	}
	return clean
}

func selectCited(hits []knowledge.Hit, citedIDs []string) []RetrievalRef {
	want := make(map[string]bool, len(citedIDs))
	for _, id := range citedIDs {
		want[id] = true
	}
	out := make([]RetrievalRef, 0, len(hits))
	for _, h := range hits {
		if want[h.FAQ.ID] {
			out = append(out, faqHitToRef(h))
		}
	}
	return out
}

// verifyGroundedAnswer is the deterministic trust boundary between a model
// response and the customer. It never uses the model's confidence as evidence:
// an accepted answer must be grounded, must not request a human, and must cite
// at least one supplied FAQ with every cited ID present in that supplied set.
// Unknown or missing citations fail closed to a human handoff.
func verifyGroundedAnswer(answer ai.AnswerResult, validHits []knowledge.Hit, confidenceThreshold float64) (bool, string, []RetrievalRef) {
	if !answer.Grounded || answer.NeedHuman || strings.TrimSpace(answer.Answer) == "" {
		return false, handoffInsufficient, nil
	}
	allowed := make(map[string]bool, len(validHits))
	for _, hit := range validHits {
		allowed[hit.FAQ.ID] = true
	}
	if len(answer.CitedFAQIDs) == 0 {
		return false, handoffCitation, nil
	}
	for _, id := range answer.CitedFAQIDs {
		if !allowed[id] {
			return false, handoffCitation, nil
		}
	}
	cited := selectCited(validHits, answer.CitedFAQIDs)
	if len(cited) == 0 {
		return false, handoffCitation, nil
	}
	if answer.Confidence < confidenceThreshold {
		return false, handoffLowConf, cited
	}
	return true, "", cited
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
	for _, p := range []string{"talk to a human", "speak to a human", "human agent", "live agent", "real person"} {
		if strings.Contains(lower, p) {
			return true
		}
	}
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
	s.notifyConversation(ctx, convID)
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

// DeleteConversationForUser permanently deletes one conversation after an
// ownership check. Database cascades remove its messages, ticket and rating.
func (s *Service) DeleteConversationForUser(ctx context.Context, userID, convID string) error {
	conv, err := s.repo.GetConversation(ctx, convID)
	if err != nil {
		return err
	}
	if conv.UserID != userID {
		return &apperr.ForbiddenError{}
	}
	if conv.LegalHold {
		return &apperr.ValidationError{Msg: "该会话处于法律保留状态，不能由客户删除；请联系管理员处理"}
	}
	if err := s.repo.DeleteConversation(ctx, convID); err != nil {
		return err
	}
	if s.cache != nil {
		s.cache.PresenceRemove(ctx, convID)
	}
	return nil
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
	s.notifyConversation(ctx, convID)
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
	s.notifyConversation(ctx, convID)
	return s.repo.GetConversationDetail(ctx, convID)
}
