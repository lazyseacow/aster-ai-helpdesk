package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"aster-ai-helpdesk/internal/conversation"
	"aster-ai-helpdesk/internal/platform/database"
)

type demoMsg struct {
	role      string
	content   string
	handoff   bool
	retrieval []conversation.RetrievalRef
}

type demoConv struct {
	user          string
	title         string
	intent        string
	status        string
	handoffReason string
	daysAgo       int
	hour          int
	rating        int
	comment       string
	msgs          []demoMsg
}

// SeedDemoData populates domain-neutral example conversations, handoff tickets
// and ratings across the last two weeks. It only runs when SEED_DEMO_DATA=true
// and the conversations table is empty, so it never touches real customer data.
func SeedDemoData(ctx context.Context, db *database.DB, adminID string, loc *time.Location) (int, error) {
	var existing int
	if err := db.Pool(ctx).QueryRow(ctx, `SELECT COUNT(*) FROM conversations`).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
		return 0, nil
	}
	// The optional demo conversations quote the domain-neutral starter FAQs.
	// If an upgraded database still has a different starter knowledge set, do
	// not create conversations whose citations would point at unrelated rows.
	var starterQuestion string
	if err := db.Pool(ctx).QueryRow(ctx, `SELECT question FROM faqs WHERE id = '10000000-0000-4000-8000-000000000001'::uuid`).Scan(&starterQuestion); err != nil ||
		starterQuestion != "如何转接人工客服？" {
		return 0, nil
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	clamp := func(t time.Time) time.Time {
		if t.After(now.Add(-2 * time.Minute)) {
			return now.Add(-time.Duration(20+len(t.String())%30) * time.Minute)
		}
		return t
	}
	five := 5.0
	ref := func(id, question, category string, score float64) []conversation.RetrievalRef {
		return []conversation.RetrievalRef{{FAQID: id, Question: question, Score: score, Category: category, Version: 1}}
	}
	faq1 := ref("10000000-0000-4000-8000-000000000001", "如何转接人工客服？", "guide", 0.8)
	faq2 := ref("10000000-0000-4000-8000-000000000002", "知识库没有答案时会怎么处理？", "policy", 0.77)
	faq3 := ref("10000000-0000-4000-8000-000000000003", "如何查看我的历史对话？", "guide", 0.79)
	faq4 := ref("10000000-0000-4000-8000-000000000004", "如何提交投诉或建议？", "general", 0.72)
	faq5 := ref("10000000-0000-4000-8000-000000000005", "如何使用本智能客服？", "guide", 0.81)
	faq6 := ref("10000000-0000-4000-8000-000000000006", "回答里的引用信息是什么？", "policy", 0.75)
	faq8 := ref("10000000-0000-4000-8000-000000000008", "服务无法使用或回复失败怎么办？", "troubleshooting", 0.78)

	convs := []demoConv{
		{
			user: "林小满", title: "如何转接人工客服？", intent: "question", status: "active", daysAgo: 0, hour: 9, rating: 5,
			comment: "一下就找到转人工入口了。",
			msgs: []demoMsg{
				{role: "user", content: "怎么联系人工客服？"},
				{role: "assistant", content: "您可以直接在对话中输入「转人工」或点击转接入口。系统会将当前会话的上下文同步给人工客服，请稍候。", retrieval: faq1},
			},
		},
		{
			user: "周予安", title: "页面一直打不开", intent: "issue", status: "active", daysAgo: 0, hour: 11, rating: 4,
			comment: "按提示排查后恢复了。",
			msgs: []demoMsg{
				{role: "user", content: "页面一直打不开怎么办？"},
				{role: "assistant", content: "请先确认网络连接正常，稍后重试或刷新页面。如果仍然失败，请记录出现时间、操作步骤和页面提示，再通过人工渠道联系管理员排查。", retrieval: faq8},
			},
		},
		{
			user: "沈知夏", title: "在哪里看之前的聊天", intent: "question", status: "active", daysAgo: 1, hour: 14, rating: 5,
			comment: "历史记录入口很清楚。",
			msgs: []demoMsg{
				{role: "user", content: "在哪里看之前的聊天记录？"},
				{role: "assistant", content: "登录后进入「我的对话」即可查看本人的历史会话，可按状态或关键词筛选，并继续未结束的对话。历史记录仅对登录账号本人可见。", retrieval: faq3},
			},
		},
		{
			user: "苏晚晴", title: "想反馈一次人工服务体验", intent: "feedback", status: "resolved", handoffReason: "llm_insufficient", daysAgo: 2, hour: 15, rating: 3,
			comment: "机器人没处理，转人工后解决了。",
			msgs: []demoMsg{
				{role: "user", content: "我想投诉昨天的人工服务态度，具体过程需要有人核实。"},
				{role: "assistant", content: "抱歉，知识库中的信息不足以准确回答这个问题。已为您转接人工客服，完整对话上下文已同步，请稍候。", handoff: true, retrieval: faq4},
				{role: "agent", content: "您好，已经收到您的反馈。我已记录您描述的服务过程和诉求，会转交负责人核实后跟进。"},
				{role: "system", content: "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。"},
			},
		},
		{
			user: "江屿", title: "发送消息失败了", intent: "issue", status: "active", daysAgo: 3, hour: 10, rating: 4,
			comment: "知道下一步怎么排查了。",
			msgs: []demoMsg{
				{role: "user", content: "我发消息一直回复失败，怎么办？"},
				{role: "assistant", content: "请先确认网络连接正常，稍后重试或刷新页面。如果智能助手暂时无法回复，系统会在条件允许时转接人工客服。您也可以记录出现时间和页面提示，联系部署方管理员排查。", retrieval: faq8},
			},
		},
		{
			user: "程澈", title: "引用信息是什么意思", intent: "question", status: "resolved", handoffReason: "user_requested", daysAgo: 4, hour: 11, rating: 5,
			comment: "解释清楚，还能核对原文。",
			msgs: []demoMsg{
				{role: "user", content: "回答下面的引用信息是什么意思？"},
				{role: "assistant", content: "引用信息表示本次回答参考了哪条已发布知识，并展示发布时的版本和答案原文片段。引用不会随之后的编辑而改变，便于回溯当时的依据。", retrieval: faq6},
				{role: "user", content: "我还想确认一个具体问题，帮我转人工吧。"},
				{role: "assistant", content: "好的，正在为您转接人工客服，本次对话的完整上下文已同步，请稍候。", handoff: true, retrieval: faq1},
				{role: "agent", content: "您好，已接入。请问您想进一步确认哪一个具体问题？"},
				{role: "system", content: "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。"},
			},
		},
		{
			user: "温以宁", title: "智能客服怎么用", intent: "question", status: "active", daysAgo: 5, hour: 16, rating: 5,
			comment: "新用户指引很实用。",
			msgs: []demoMsg{
				{role: "user", content: "这个智能客服应该怎么用？"},
				{role: "assistant", content: "在输入框中直接用自然语言描述问题即可。系统会识别诉求、检索已发布知识并给出带引用的回答；追问时可以继续使用上下文。需要人工处理或对回答有疑问时，可随时输入「转人工」。", retrieval: faq5},
			},
		},
		{
			user: "白露", title: "知识库没有答案会怎么处理", intent: "question", status: "active", daysAgo: 6, hour: 13, rating: 0,
			msgs: []demoMsg{
				{role: "user", content: "知识库没有答案时会怎么处理？"},
				{role: "assistant", content: "当问题与已发布知识的匹配度不足，或模型无法从知识中确认答案时，系统不会编造回答，而是为您转接人工客服，并同步必要的对话上下文。", retrieval: faq2},
			},
		},
	}

	created := 0
	for _, dc := range convs {
		base := today.AddDate(0, 0, -dc.daysAgo).Add(time.Duration(dc.hour)*time.Hour + time.Duration((dc.rating*7+dc.daysAgo*3)%50)*time.Minute)
		base = clamp(base)
		var userID string
		if err := db.Pool(ctx).QueryRow(ctx, `
			INSERT INTO users (name, role, is_guest, created_at, updated_at)
			VALUES ($1, 'customer', TRUE, $2, $2) RETURNING id::text`, dc.user, base.Add(-48*time.Hour)).Scan(&userID); err != nil {
			return created, fmt.Errorf("seed user %s: %w", dc.user, err)
		}

		status := dc.status
		var handoffAt, resolvedAt *time.Time
		msgTimes := make([]time.Time, len(dc.msgs))
		cursor := base
		for i := range dc.msgs {
			msgTimes[i] = cursor
			cursor = cursor.Add(time.Duration(40+i*25) * time.Second)
		}
		lastAt := cursor
		if status == "resolved" {
			h := base.Add(35 * time.Second)
			r := lastAt.Add(-10 * time.Second)
			handoffAt, resolvedAt = &h, &r
		}
		var handoffReason *string
		if dc.handoffReason != "" {
			hr := dc.handoffReason
			handoffReason = &hr
		}
		var convID string
		if err := db.Pool(ctx).QueryRow(ctx, `
			INSERT INTO conversations (user_id, title, intent, intent_confidence, status, handoff_reason, handoff_at, resolved_at, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			RETURNING id::text`,
			userID, dc.title, dc.intent, 0.86, status, handoffReason, handoffAt, resolvedAt, base, lastAt).Scan(&convID); err != nil {
			return created, fmt.Errorf("seed conversation: %w", err)
		}

		for i, m := range dc.msgs {
			raw := []byte("[]")
			if len(m.retrieval) > 0 {
				raw, _ = json.Marshal(m.retrieval)
			}
			if _, err := db.Pool(ctx).Exec(ctx, `
				INSERT INTO messages (conversation_id, role, content, intent, intent_confidence, retrieval, handoff, latency_ms, created_at)
				VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb, $7, $8, $9)`,
				convID, m.role, m.content, nullIf(m.role == "user", dc.intent), nullIf(m.role == "user", five), raw, m.handoff, 820+i*140, msgTimes[i]); err != nil {
				return created, fmt.Errorf("seed message: %w", err)
			}
		}

		if dc.handoffReason != "" {
			var assigned *string
			if adminID != "" {
				assigned = &adminID
			}
			ticketCreated := base.Add(35 * time.Second)
			firstResp := base.Add(2*time.Minute + 10*time.Second)
			ticketResolved := lastAt
			if _, err := db.Pool(ctx).Exec(ctx, `
				INSERT INTO handoff_tickets (conversation_id, user_id, reason, status, assigned_to, created_at, first_response_at, resolved_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, 'resolved', $4::uuid, $5, $6, $7, $7)`,
				convID, userID, dc.handoffReason, assigned, ticketCreated, firstResp, ticketResolved); err != nil {
				return created, fmt.Errorf("seed ticket: %w", err)
			}
		}

		if dc.rating > 0 {
			ratedAt := clamp(lastAt.Add(4 * time.Minute))
			if _, err := db.Pool(ctx).Exec(ctx, `
				INSERT INTO ratings (conversation_id, user_id, score, comment, created_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, $4, $5, $5)`,
				convID, userID, dc.rating, dc.comment, ratedAt); err != nil {
				return created, fmt.Errorf("seed rating: %w", err)
			}
		}
		created++
	}
	return created, nil
}

func nullIf(cond bool, v any) any {
	if cond {
		return v
	}
	return nil
}
