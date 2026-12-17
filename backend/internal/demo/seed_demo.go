package demo

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"aster-support/internal/conversation"
	"aster-support/internal/platform/database"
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

// SeedDemoData populates realistic conversations, handoff tickets and ratings
// across the last two weeks. It only runs when SEED_DEMO_DATA=true and the
// conversations table is empty, so it never touches real customer data.
func SeedDemoData(ctx context.Context, db *database.DB, adminID string, loc *time.Location) (int, error) {
	var existing int
	if err := db.Pool().QueryRow(ctx, `SELECT COUNT(*) FROM conversations`).Scan(&existing); err != nil {
		return 0, err
	}
	if existing > 0 {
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

	ref := func(id, q, cat string, score float64) []conversation.RetrievalRef {
		return []conversation.RetrievalRef{{FAQID: id, Question: q, Score: score, Category: cat}}
	}
	faqRefund2 := ref("10000000-0000-4000-8000-000000000002", "退款多久能到账？", "refund", 0.78)
	faqRefund1 := ref("10000000-0000-4000-8000-000000000001", "退款申请条件与流程是什么？", "refund", 0.74)
	faqRefund5 := ref("10000000-0000-4000-8000-000000000005", "退款申请被拒绝了怎么办？", "refund", 0.72)
	faqRefund6 := ref("10000000-0000-4000-8000-000000000006", "退货运费由谁承担？运费险怎么赔？", "refund", 0.7)
	faqOrder7 := ref("10000000-0000-4000-8000-000000000007", "如何查询我的订单？", "order_query", 0.7)
	faqOrder8 := ref("10000000-0000-4000-8000-000000000008", "如何查看物流？物流异常怎么办？", "order_query", 0.76)
	faqOrder9 := ref("10000000-0000-4000-8000-000000000009", "如何取消订单或修改收货地址？", "order_query", 0.79)
	faqOrder10 := ref("10000000-0000-4000-8000-000000000010", "下单后多久发货？", "order_query", 0.75)
	faqOrder11 := ref("10000000-0000-4000-8000-000000000011", "如何申请发票？", "order_query", 0.77)
	faqTech12 := ref("10000000-0000-4000-8000-000000000012", "无法登录或忘记密码怎么办？", "tech_support", 0.8)
	faqTech13 := ref("10000000-0000-4000-8000-000000000013", "App 闪退、卡顿或无法打开怎么办？", "tech_support", 0.82)
	faqTech14 := ref("10000000-0000-4000-8000-000000000014", "支付失败或重复扣款怎么办？", "tech_support", 0.76)
	faqTech15 := ref("10000000-0000-4000-8000-000000000015", "收不到短信验证码怎么办？", "tech_support", 0.78)
	faqTech16 := ref("10000000-0000-4000-8000-000000000016", "蓝牙或智能设备连接失败怎么办？", "tech_support", 0.73)
	faqTech17 := ref("10000000-0000-4000-8000-000000000017", "如何注销账号？注销后数据还在吗？", "tech_support", 0.71)
	faqGeneral20 := ref("10000000-0000-4000-8000-000000000020", "会员积分如何获取和使用？", "general", 0.69)

	convs := []demoConv{
		{
			user: "林小满", title: "退款多久能到账？", intent: "refund", status: "active", daysAgo: 0, hour: 9, rating: 5,
			comment: "解释得很清楚，知道要等几天了。",
			msgs: []demoMsg{
				{role: "user", content: "我昨天申请的退款，钱什么时候能到账？"},
				{role: "assistant", content: "退款审核通过后会按原支付渠道退回：\n• 微信 / 支付宝：1–3 个工作日；\n• 银行卡：3–7 个工作日；\n• 信用卡：7–15 个工作日（以发卡行入账为准）。\n\n如果超过上述时间仍未到账，可以提供订单号和支付流水号，我帮您转接人工客服核查。", retrieval: faqRefund2},
			},
		},
		{
			user: "周予安", title: "App 打开就闪退", intent: "tech_support", status: "active", daysAgo: 0, hour: 10, rating: 0,
			msgs: []demoMsg{
				{role: "user", content: "App 今天更新完打开就闪退，重启也没用。"},
				{role: "assistant", content: "请依次尝试：\n1. 确认 App 已更新至最新版本（iOS 14 / Android 8 及以上）；\n2. 清理 App 缓存（我的 → 设置 → 清除缓存）；\n3. 重启手机后重新打开；\n4. 仍闪退可卸载重装，卸载前请确认账号已绑定手机号。\n\n如果还是不行，请提供手机型号、系统版本和闪退截图，我帮您转交技术同事排查。", retrieval: faqTech13},
			},
		},
		{
			user: "顾清和", title: "帮我写一首关于月亮的诗", intent: "other", status: "resolved", handoffReason: "out_of_scope", daysAgo: 0, hour: 11, rating: 4,
			comment: "虽然不在业务范围，但客服态度很好。",
			msgs: []demoMsg{
				{role: "user", content: "帮我写一首关于月亮的诗吧。"},
				{role: "assistant", content: "抱歉，这个问题超出了我的知识库范围，我暂时无法给出可靠回答。已为您转接人工客服，本次对话的完整上下文会一并同步给人工客服，请稍候。", handoff: true},
				{role: "agent", content: "您好，我是人工客服小顾。写诗不在我们的业务范围内，不过很高兴为您服务～ 如果您有订单、退款或产品使用方面的问题，随时告诉我。"},
				{role: "system", content: "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。"},
			},
		},
		{
			user: "沈知夏", title: "快递三天没更新了", intent: "order_query", status: "active", daysAgo: 1, hour: 14, rating: 4,
			comment: "给了排查建议，已经联系快递员了。",
			msgs: []demoMsg{
				{role: "user", content: "我的快递三天没有更新物流了，怎么回事？"},
				{role: "assistant", content: "查看路径：「我的订单」→ 点击订单 →「查看物流」。\n\n• 发货后 24 小时内物流信息可能尚未更新；\n• 若超过 48 小时无揽收记录，或物流停滞超过 3 天，可以联系人工客服，我们会向承运商发起查询；\n• 显示已签收但未收到包裹，请先联系快递员或驿站核实。", retrieval: faqOrder8},
				{role: "user", content: "好的，那我现在怎么联系承运商？"},
				{role: "assistant", content: "您可以在「查看物流」页面点击承运商电话直接联系，也可以把订单号发给我，我为您转接人工客服协助发起查询。", retrieval: faqOrder8},
			},
		},
		{
			user: "许嘉木", title: "怎么修改收货地址", intent: "order_query", status: "active", daysAgo: 1, hour: 16, rating: 5,
			comment: "按步骤一下就改好了。",
			msgs: []demoMsg{
				{role: "user", content: "刚下单发现地址填错了，还能改吗？"},
				{role: "assistant", content: "如果订单还未发货，可以进入「我的订单」→ 订单详情 → 点击「修改地址」，修改后立即生效。\n\n如果已经发货则无法修改地址，可以联系快递员拒收，包裹退回仓库后系统会为您办理退款。", retrieval: faqOrder9},
			},
		},
		{
			user: "苏晚晴", title: "退款申请被拒绝了", intent: "refund", status: "active", daysAgo: 1, hour: 19, rating: 4,
			comment: "知道怎么申诉了。",
			msgs: []demoMsg{
				{role: "user", content: "我申请退款被拒绝了，说商品已拆封，怎么办？"},
				{role: "assistant", content: "退款被拒绝通常是因为商品已拆封影响二次销售、凭证不足或超过售后期。\n\n处理方式：\n• 在售后详情页查看具体拒绝原因；\n• 补充商品照片、开箱视频或物流凭证后，可在 48 小时内发起一次申诉；\n• 申诉后由高级客服在 48 小时内复核。\n\n如仍有争议，可以直接转接人工客服协助处理。", retrieval: faqRefund5},
			},
		},
		{
			user: "江屿", title: "收不到短信验证码", intent: "tech_support", status: "active", daysAgo: 2, hour: 10, rating: 5,
			comment: "关闭拦截后就收到了，感谢！",
			msgs: []demoMsg{
				{role: "user", content: "登录的时候一直收不到短信验证码。"},
				{role: "assistant", content: "请检查：\n1. 手机号是否正确，是否开启了短信拦截 / 骚扰拦截；\n2. 信号是否正常，可开关飞行模式后重试；\n3. 同一手机号 60 秒内只能发送一次，每日上限 10 次；\n4. 虚拟运营商或携号转网号码可能无法接收，可尝试语音验证码或联系人工客服。", retrieval: faqTech15},
				{role: "user", content: "好像是被手机管家拦截了，现在收到了，谢谢。"},
				{role: "assistant", content: "太好了，问题解决就好。如果之后还有登录或验证码方面的问题，随时找我。", retrieval: faqTech15},
			},
		},
		{
			user: "温以宁", title: "重复扣款了怎么办", intent: "tech_support", status: "resolved", handoffReason: "llm_insufficient", daysAgo: 2, hour: 15, rating: 3,
			comment: "问题解决了，但等待人工接入花了些时间。",
			msgs: []demoMsg{
				{role: "user", content: "我支付的时候卡了一下，结果扣了两次款，订单只有一个。"},
				{role: "assistant", content: "抱歉，知识库中的信息不足以准确回答这个问题。已为您转接人工客服，完整对话上下文已同步，请稍候。", handoff: true, retrieval: faqTech14},
				{role: "agent", content: "您好，已为您核实到尾号 8842 的支付流水存在重复扣款，系统将在 1–3 个工作日内原路退回多扣的款项，最迟 7 个工作日到账，请您留意。"},
				{role: "user", content: "好的，那我等等，谢谢。"},
				{role: "agent", content: "不客气，如超过 7 个工作日仍未到账，请随时联系我们。"},
				{role: "system", content: "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。"},
			},
		},
		{
			user: "程澈", title: "发票怎么开", intent: "order_query", status: "active", daysAgo: 3, hour: 11, rating: 5,
			comment: "很清晰，已经申请好了。",
			msgs: []demoMsg{
				{role: "user", content: "确认收货了，在哪里申请电子发票？"},
				{role: "assistant", content: "确认收货后进入「我的订单」→ 订单详情 →「申请开票」，填写抬头和税号即可。\n\n• 电子普通发票：提交后 1–3 个工作日发送至预留邮箱；\n• 增值税专用发票：需提供完整开票资料，5 个工作日内开具并寄出；\n• 发票金额为实付金额，优惠券抵扣部分不开票。", retrieval: faqOrder11},
			},
		},
		{
			user: "宋清欢", title: "蓝牙连不上手表", intent: "tech_support", status: "active", daysAgo: 4, hour: 20, rating: 4,
			comment: "按方法重新配对成功了。",
			msgs: []demoMsg{
				{role: "user", content: "智能手表一直连不上手机蓝牙，怎么办？"},
				{role: "assistant", content: "请依次排查：\n1. 确认手机蓝牙和定位权限已开启（Android 需同时开启定位）；\n2. 将设备靠近手机（10 米以内），重启设备与手机蓝牙；\n3. 在 App 中删除旧配对记录后重新添加设备；\n4. 确认设备电量充足且未被其他手机占用连接；\n5. 仍失败可在 App「设备管理」中提交设备型号与固件版本，我们会安排技术排查。", retrieval: faqTech16},
			},
		},
		{
			user: "白露", title: "用了优惠券退款怎么算", intent: "refund", status: "active", daysAgo: 5, hour: 13, rating: 4,
			comment: "明白了，按比例退是合理的。",
			msgs: []demoMsg{
				{role: "user", content: "我买了两件东西用了满减券，只想退其中一件，退款金额怎么算？"},
				{role: "assistant", content: "支持部分退款：在「我的订单」→「申请售后」中选择「仅退款」，勾选需要退款的商品即可。\n\n优惠券和满减按商品实付金额比例分摊，退款金额以售后页显示为准；整单退货后优惠券是否退回，以券面规则为准（已过期券不补发）。", retrieval: faqRefund1},
			},
		},
		{
			user: "陆星河", title: "下单后多久发货", intent: "order_query", status: "active", daysAgo: 6, hour: 9, rating: 5,
			comment: "回答很快。",
			msgs: []demoMsg{
				{role: "user", content: "昨晚下的单，一般多久发货？"},
				{role: "assistant", content: "• 现货商品：付款后 24–48 小时内发出；\n• 预售商品：以商品详情页标注的发货时间为准；\n• 大促期间（618 / 双 11 等）：发货时间可能延长至 72 小时内。\n\n发货后系统会发送通知，您也可以在「我的订单」中查看物流。", retrieval: faqOrder10},
			},
		},
		{
			user: "叶知秋", title: "帮我查上个月的订单", intent: "order_query", status: "resolved", handoffReason: "out_of_scope", daysAgo: 7, hour: 17, rating: 2,
			comment: "机器人查不到我的订单，转人工后解决了，但等了几分钟。",
			msgs: []demoMsg{
				{role: "user", content: "帮我查一下我上个月 18 号买的那单，订单号不记得了。"},
				{role: "assistant", content: "抱歉，这个问题超出了我的知识库范围，我暂时无法给出可靠回答。已为您转接人工客服，本次对话的完整上下文会一并同步给人工客服，请稍候。", handoff: true, retrieval: faqOrder7},
				{role: "agent", content: "您好，已根据您的账号查到上月 18 号的订单，商品已签收。请问您是想查询物流、申请售后，还是需要发票呢？"},
				{role: "user", content: "想申请发票，谢谢。"},
				{role: "agent", content: "好的，已为您登记电子发票申请，预计 1–3 个工作日发送到您的邮箱。"},
				{role: "system", content: "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。"},
			},
		},
		{
			user: "夏栀", title: "忘记密码登录不了", intent: "tech_support", status: "active", daysAgo: 8, hour: 12, rating: 5,
			comment: "重置密码的步骤很清楚。",
			msgs: []demoMsg{
				{role: "user", content: "密码忘了登不上，试了好几次都说密码错误。"},
				{role: "assistant", content: "请按以下步骤处理：\n1. 在登录页点击「忘记密码」，通过手机验证码或邮箱重置密码；\n2. 确认账号是否为注册时使用的手机号 / 邮箱；\n3. 连续输错 5 次密码会锁定 15 分钟，请稍后再试；\n4. 仍无法登录，请确认 App 已更新至最新版本，或转接人工客服核实账号状态。", retrieval: faqTech12},
			},
		},
		{
			user: "方既白", title: "退货运费谁承担", intent: "refund", status: "active", daysAgo: 9, hour: 15, rating: 4,
			comment: "",
			msgs: []demoMsg{
				{role: "user", content: "商品有质量问题，退货的运费谁出？"},
				{role: "assistant", content: "质量问题、发错货或与描述不符：退货运费由商家承担，请先垫付并保留凭证，售后完成后报销。\n\n7 天无理由退货：退货运费由买家承担。\n如果订单含运费险：寄回后系统自动理赔，赔付金额以保险公司核定为准，通常 48 小时内到账。", retrieval: faqRefund6},
			},
		},
		{
			user: "南乔", title: "账号怎么注销", intent: "tech_support", status: "active", daysAgo: 11, hour: 10, rating: 5,
			comment: "流程和冷静期都讲明白了。",
			msgs: []demoMsg{
				{role: "user", content: "不想用这个账号了，怎么注销？"},
				{role: "assistant", content: "注销路径：「我的」→「设置」→「账号与安全」→「注销账号」。\n\n• 提交后进入 7 天冷静期，期间重新登录即可撤销注销；\n• 冷静期结束后账号及个人信息将被删除或匿名化；\n• 依据法律法规，订单、售后和发票记录会在法定期限内保留，不再用于其他目的。", retrieval: faqTech17},
			},
		},
		{
			user: "谢知遥", title: "会员积分怎么用", intent: "other", status: "active", daysAgo: 13, hour: 16, rating: 4,
			comment: "顺便知道了积分规则。",
			msgs: []demoMsg{
				{role: "user", content: "会员积分怎么抵扣？会过期吗？"},
				{role: "assistant", content: "• 获取：每消费 1 元累计 1 积分，确认收货后到账；\n• 使用：100 积分可抵扣 1 元，单笔订单最高抵扣实付金额的 20%；\n• 有效期：积分自到账起 12 个月内有效，过期自动清零；\n• 退款时，已抵扣的积分按比例退回账户。", retrieval: faqGeneral20},
			},
		},
	}

	created := 0
	for _, dc := range convs {
		base := today.AddDate(0, 0, -dc.daysAgo).Add(time.Duration(dc.hour)*time.Hour + time.Duration((dc.rating*7+dc.daysAgo*3)%50)*time.Minute)
		base = clamp(base)
		var userID string
		if err := db.Pool().QueryRow(ctx, `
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
		var convID string
		var handoffReason *string
		if dc.handoffReason != "" {
			hr := dc.handoffReason
			handoffReason = &hr
		}
		if err := db.Pool().QueryRow(ctx, `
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
			if _, err := db.Pool().Exec(ctx, `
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
			if _, err := db.Pool().Exec(ctx, `
				INSERT INTO handoff_tickets (conversation_id, user_id, reason, status, assigned_to, created_at, first_response_at, resolved_at, updated_at)
				VALUES ($1::uuid, $2::uuid, $3, 'resolved', $4::uuid, $5, $6, $7, $7)`,
				convID, userID, dc.handoffReason, assigned, ticketCreated, firstResp, ticketResolved); err != nil {
				return created, fmt.Errorf("seed ticket: %w", err)
			}
		}

		if dc.rating > 0 {
			ratedAt := clamp(lastAt.Add(4 * time.Minute))
			if _, err := db.Pool().Exec(ctx, `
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
