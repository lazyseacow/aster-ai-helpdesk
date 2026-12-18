package profile

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
)

type IntentDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords,omitempty"`
}

type CategoryDef struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

type Profile struct {
	BrandName      string        `json:"brand_name"`
	AssistantName  string        `json:"assistant_name"`
	ServiceScope   string        `json:"service_scope"`
	WelcomeMessage string        `json:"welcome_message"`
	Placeholder    string        `json:"placeholder"`
	QuickQuestions []string      `json:"quick_questions"`
	Intents        []IntentDef   `json:"intents"`
	Categories     []CategoryDef `json:"categories"`
	SystemGuidance string        `json:"system_guidance"`
	UpdatedAt      time.Time     `json:"updated_at,omitempty"`
}

// PublicProfile is the subset exposed by GET /api/meta. System guidance and
// demo/intent keywords stay behind the admin API.
type PublicProfile struct {
	BrandName      string        `json:"brand_name"`
	AssistantName  string        `json:"assistant_name"`
	ServiceScope   string        `json:"service_scope"`
	WelcomeMessage string        `json:"welcome_message"`
	Placeholder    string        `json:"placeholder"`
	QuickQuestions []string      `json:"quick_questions"`
	Intents        []IntentDef   `json:"intents"`
	Categories     []CategoryDef `json:"categories"`
}

func (p Profile) Public() PublicProfile {
	intents := make([]IntentDef, len(p.Intents))
	for i, d := range p.Intents {
		intents[i] = IntentDef{Key: d.Key, Label: d.Label, Description: d.Description}
	}
	return PublicProfile{
		BrandName: p.BrandName, AssistantName: p.AssistantName, ServiceScope: p.ServiceScope,
		WelcomeMessage: p.WelcomeMessage, Placeholder: p.Placeholder,
		QuickQuestions: append([]string{}, p.QuickQuestions...), Intents: intents,
		Categories: append([]CategoryDef{}, p.Categories...),
	}
}

func Default() Profile {
	return Profile{
		BrandName:      "Aster",
		AssistantName:  "Aster 智能助手",
		ServiceScope:   "面向多行业、多业务团队的通用智能客服",
		WelcomeMessage: "您好，我是 Aster 智能助手。请直接描述您的问题，我会依据已发布的知识为您解答；无法确认时，会为您转接人工客服。",
		Placeholder:    "请描述您的问题…",
		QuickQuestions: []string{
			"如何转接人工客服？",
			"知识库没有答案时会怎么处理？",
			"如何查看我的历史对话？",
			"如何提交投诉或建议？",
		},
		Intents: []IntentDef{
			{Key: "question", Label: "信息咨询", Description: "政策、规则、流程、条件等通用信息查询", Keywords: []string{"怎么", "如何", "是什么", "什么是", "能否", "可以吗", "多久", "在哪里", "流程", "规则", "标准", "时间", "为什么"}},
			{Key: "issue", Label: "问题报障", Description: "功能异常、失败、故障或无法正常使用", Keywords: []string{"报错", "失败", "无法", "不能", "打不开", "登录不了", "异常", "故障", "卡住", "崩溃", "收不到", "没反应", "用不了", "不工作", "错误"}},
			{Key: "request", Label: "业务办理", Description: "申请、变更、取消、开通等需要执行操作的诉求", Keywords: []string{"申请", "办理", "取消", "修改", "变更", "开通", "关闭", "提交", "绑定", "解绑", "预约", "续费", "升级", "注销", "删除"}},
			{Key: "feedback", Label: "投诉建议", Description: "投诉、建议、评价、催办或服务体验反馈", Keywords: []string{"投诉", "建议", "不满", "太慢", "态度", "差评", "催一下", "反馈", "举报", "体验"}},
			{Key: "other", Label: "其他", Description: "无法归入以上类别、闲聊或信息不足的咨询"},
		},
		Categories: []CategoryDef{
			{Key: "general", Label: "综合知识", Description: "通用规则、介绍与暂未归类的知识"},
			{Key: "guide", Label: "操作指南", Description: "步骤、路径与使用方法"},
			{Key: "policy", Label: "政策规则", Description: "服务政策、条件、时效与边界"},
			{Key: "troubleshooting", Label: "故障排查", Description: "异常现象、排查步骤与恢复方式"},
		},
	}
}

var slugRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func ValidSlug(s string) bool { return slugRe.MatchString(s) }

func NormalizeAndValidate(p Profile) (Profile, error) {
	p.BrandName = strings.TrimSpace(p.BrandName)
	p.AssistantName = strings.TrimSpace(p.AssistantName)
	p.ServiceScope = strings.TrimSpace(p.ServiceScope)
	p.WelcomeMessage = strings.TrimSpace(p.WelcomeMessage)
	p.Placeholder = strings.TrimSpace(p.Placeholder)
	p.SystemGuidance = strings.TrimSpace(p.SystemGuidance)
	if p.BrandName == "" {
		p.BrandName = "Aster"
	}
	if p.AssistantName == "" {
		p.AssistantName = "智能助手"
	}
	if p.WelcomeMessage == "" {
		p.WelcomeMessage = Default().WelcomeMessage
	}
	if p.Placeholder == "" {
		p.Placeholder = "请描述您的问题…"
	}
	for name, item := range map[string]struct {
		s string
		n int
	}{
		"品牌名称": {p.BrandName, 60}, "助手名称": {p.AssistantName, 60},
		"服务范围": {p.ServiceScope, 500}, "欢迎语": {p.WelcomeMessage, 500},
		"输入提示": {p.Placeholder, 120}, "业务规则提示": {p.SystemGuidance, 3000},
	} {
		if utf8.RuneCountInString(item.s) > item.n {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("%s不能超过 %d 个字符", name, item.n)}
		}
	}
	if len(p.QuickQuestions) > 8 {
		return p, &apperr.ValidationError{Msg: "快捷问题最多 8 个"}
	}
	qs := make([]string, 0, len(p.QuickQuestions))
	seenQ := map[string]bool{}
	for _, q := range p.QuickQuestions {
		q = strings.TrimSpace(q)
		if q == "" || seenQ[q] {
			continue
		}
		if utf8.RuneCountInString(q) > 120 {
			return p, &apperr.ValidationError{Msg: "单个快捷问题不能超过 120 个字符"}
		}
		seenQ[q] = true
		qs = append(qs, q)
	}
	p.QuickQuestions = qs
	if len(p.Intents) == 0 || len(p.Intents) > 16 {
		return p, &apperr.ValidationError{Msg: "意图数量需在 1–16 之间"}
	}
	seen := map[string]bool{}
	hasOther := false
	for i := range p.Intents {
		d := &p.Intents[i]
		d.Key = strings.TrimSpace(d.Key)
		d.Label = strings.TrimSpace(d.Label)
		d.Description = strings.TrimSpace(d.Description)
		if !ValidSlug(d.Key) {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 key %q 不合法，应为小写字母开头的 slug", d.Key)}
		}
		if seen[d.Key] {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 key %q 重复", d.Key)}
		}
		seen[d.Key] = true
		if d.Label == "" || utf8.RuneCountInString(d.Label) > 40 {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 %s 的名称长度需为 1–40", d.Key)}
		}
		if utf8.RuneCountInString(d.Description) > 200 {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 %s 的描述不能超过 200 个字符", d.Key)}
		}
		if len(d.Keywords) > 32 {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 %s 的关键词最多 32 个", d.Key)}
		}
		kws := make([]string, 0, len(d.Keywords))
		seenK := map[string]bool{}
		for _, k := range d.Keywords {
			k = strings.TrimSpace(k)
			if k == "" || seenK[strings.ToLower(k)] {
				continue
			}
			if utf8.RuneCountInString(k) > 40 {
				return p, &apperr.ValidationError{Msg: fmt.Sprintf("意图 %s 的单个关键词不能超过 40 个字符", d.Key)}
			}
			seenK[strings.ToLower(k)] = true
			kws = append(kws, k)
		}
		d.Keywords = kws
		if d.Key == "other" {
			hasOther = true
		}
	}
	if !hasOther {
		return p, &apperr.ValidationError{Msg: "意图必须包含 key=other，作为无法归类时的回退"}
	}
	if len(p.Categories) == 0 || len(p.Categories) > 32 {
		return p, &apperr.ValidationError{Msg: "分类数量需在 1–32 之间"}
	}
	seen = map[string]bool{}
	hasGeneral := false
	for i := range p.Categories {
		d := &p.Categories[i]
		d.Key, d.Label, d.Description = strings.TrimSpace(d.Key), strings.TrimSpace(d.Label), strings.TrimSpace(d.Description)
		if !ValidSlug(d.Key) {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("分类 key %q 不合法，应为小写字母开头的 slug", d.Key)}
		}
		if seen[d.Key] {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("分类 key %q 重复", d.Key)}
		}
		seen[d.Key] = true
		if d.Label == "" || utf8.RuneCountInString(d.Label) > 40 {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("分类 %s 的名称长度需为 1–40", d.Key)}
		}
		if utf8.RuneCountInString(d.Description) > 200 {
			return p, &apperr.ValidationError{Msg: fmt.Sprintf("分类 %s 的描述不能超过 200 个字符", d.Key)}
		}
		if d.Key == "general" {
			hasGeneral = true
		}
	}
	if !hasGeneral {
		return p, &apperr.ValidationError{Msg: "分类必须包含 key=general，作为默认分类"}
	}
	return p, nil
}
