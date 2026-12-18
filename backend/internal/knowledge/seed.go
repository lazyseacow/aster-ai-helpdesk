package knowledge

import (
	"context"
	"fmt"
)

// seedFAQs is a domain-neutral starter kit for a fresh installation. It helps
// an operator validate the conversation, citation and handoff flows; replace or
// import your own knowledge before production use. Existing FAQs are never
// overwritten because seeds use deterministic IDs with ON CONFLICT DO NOTHING.
var seedFAQs = []FAQ{
	{
		ID: "10000000-0000-4000-8000-000000000001", Category: "guide", IsActive: true,
		Question:         "如何转接人工客服？",
		Answer:           "您可以直接在对话中输入「转人工」或点击转接入口。系统会将当前会话的上下文同步给人工客服。若问题超出知识库、信息不足或模型服务不可用，系统也会自动为您转接人工客服，请稍候。",
		Keywords:         []string{"转人工", "人工客服", "真人客服", "联系人工"},
		SimilarQuestions: []string{"怎么找人工？", "我要和真人沟通", "人工客服在哪里？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000002", Category: "policy", IsActive: true,
		Question:         "知识库没有答案时会怎么处理？",
		Answer:           "当问题与已发布知识的匹配度不足，或模型无法从知识中确认答案时，系统不会编造回答，而是为您转接人工客服，并同步必要的对话上下文。人工客服无法立即接入时，会话会保留在等待队列中。",
		Keywords:         []string{"没有答案", "知识库", "不确定", "超出范围", "转人工"},
		SimilarQuestions: []string{"找不到答案怎么办？", "机器人不知道的问题怎么处理？", "超出知识库范围会怎样？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000003", Category: "guide", IsActive: true,
		Question:         "如何查看我的历史对话？",
		Answer:           "登录后进入「我的对话」即可查看本人的历史会话，可按状态或关键词筛选，并继续未结束的对话。历史记录仅对登录账号本人可见；通过网站嵌入组件发起的访客会话与登录账号相互隔离。",
		Keywords:         []string{"历史对话", "对话记录", "我的对话", "历史记录"},
		SimilarQuestions: []string{"在哪里看之前的聊天？", "怎么查看历史会话？", "聊天记录保存在哪里？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000004", Category: "general", IsActive: true,
		Question:         "如何提交投诉或建议？",
		Answer:           "您可以直接描述遇到的问题、服务体验或改进建议。智能助手会先尝试依据已发布知识解答；涉及具体服务过程、人员或需要人工核实的事项，请通过转人工入口联系人工客服，以便记录并跟进。",
		Keywords:         []string{"投诉", "建议", "反馈", "不满", "服务体验"},
		SimilarQuestions: []string{"我要投诉怎么办？", "怎么提建议？", "对服务不满意找谁？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000005", Category: "guide", IsActive: true,
		Question:         "如何使用本智能客服？",
		Answer:           "在输入框中直接用自然语言描述问题即可。系统会识别诉求、检索已发布知识并给出带引用的回答；追问时可以继续使用上下文。需要人工处理或对回答有疑问时，可随时输入「转人工」。回答下方会展示参考的知识条目和版本，便于核对。",
		Keywords:         []string{"如何使用", "怎么使用", "使用方法", "智能客服", "提问"},
		SimilarQuestions: []string{"这个助手怎么用？", "怎样向智能客服提问？", "如何使用在线客服？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000006", Category: "policy", IsActive: true,
		Question:         "回答里的引用信息是什么？",
		Answer:           "引用信息表示本次回答参考了哪条已发布知识，并展示发布时的版本和答案原文片段。引用不会随之后的编辑而改变，便于回溯当时的依据。若引用与您的实际问题不相关，可以转人工客服进一步确认。",
		Keywords:         []string{"引用", "来源", "参考", "知识条目", "依据"},
		SimilarQuestions: []string{"回答的来源是什么？", "引用有什么用？", "怎么知道回答是否可靠？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000007", Category: "policy", IsActive: true,
		Question:         "我的对话和个人信息如何被处理？",
		Answer:           "会话、消息和评分保存在部署方配置的数据库中，用于提供、排查和改进本服务。系统可能将必要的对话上下文发送给部署方配置的模型服务；网站嵌入组件的访客会话与登录客户账号相互隔离。具体保留期限、导出或删除方式以部署方的隐私政策为准，您也可以通过人工客服提出相关请求。",
		Keywords:         []string{"隐私", "个人信息", "数据", "对话记录", "删除", "保留"},
		SimilarQuestions: []string{"我的聊天记录安全吗？", "数据保存在哪里？", "怎么删除我的对话数据？"},
	},
	{
		ID: "10000000-0000-4000-8000-000000000008", Category: "troubleshooting", IsActive: true,
		Question:         "服务无法使用或回复失败怎么办？",
		Answer:           "请先确认网络连接正常，稍后重试或刷新页面。如果智能助手暂时无法回复，系统会在条件允许时转接人工客服。若仍然失败，请记录出现时间、操作步骤和页面提示，再通过人工渠道联系部署方管理员排查。",
		Keywords:         []string{"无法使用", "回复失败", "发送失败", "报错", "打不开", "没反应"},
		SimilarQuestions: []string{"发送消息失败怎么办？", "页面打不开怎么处理？", "系统报错怎么办？"},
	},
}

func (s *Repository) SeedFAQs(ctx context.Context) error {
	return s.SeedFAQs2(ctx, seedFAQs)
}

func (s *Repository) SeedFAQs2(ctx context.Context, faqs []FAQ) error {
	for _, f := range faqs {
		if _, err := s.db.Pool(ctx).Exec(ctx, `
			INSERT INTO faqs (id, question, answer, category, keywords, similar_questions, is_active, created_at, updated_at)
			VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, now(), now())
			ON CONFLICT (id) DO NOTHING`,
			f.ID, f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions, f.IsActive); err != nil {
			return fmt.Errorf("seed faq %s: %w", f.ID, err)
		}
	}
	return nil
}
