package ai

import (
	"context"
	"testing"
)

func TestLocalEmbedderRelevance(t *testing.T) {
	e := NewLocalEmbedder(384)
	refundFaq := FAQEmbeddingText(
		"退款多久能到账？",
		"退款审核通过后按原支付渠道退回，到账时间如下：微信/支付宝1-3个工作日；银行卡3-7个工作日；信用卡7-15个工作日。",
		"refund",
		[]string{"退款到账", "到账时间", "多久到账", "几天到账", "原路退回"},
		[]string{"退款什么时候到账？", "钱多久能退回来？"},
	)
	orderFaq := FAQEmbeddingText(
		"如何查询我的订单？",
		"登录账号后进入「我的订单」即可查看全部订单及状态，支持按订单号、商品名称或下单时间筛选。",
		"order_query",
		[]string{"订单查询", "查订单", "我的订单", "订单号", "订单状态"},
		[]string{"怎么查我的订单？", "订单在哪里看？"},
	)
	queries := []string{"钱什么时候退回来", "帮我写一首关于月亮的诗", "退款多久到账", "今天天气怎么样"}
	vecs, _ := e.Embed(context.Background(), append(queries, refundFaq, orderFaq))
	for i, q := range queries {
		t.Logf("query=%q refund=%.4f order=%.4f", q, Cosine(vecs[i], vecs[len(queries)]), Cosine(vecs[i], vecs[len(queries)+1]))
	}
	if s := Cosine(vecs[0], vecs[len(queries)]); s < 0.32 {
		t.Errorf("expected paraphrase '钱什么时候退回来' to match refund FAQ, got %.4f", s)
	}
	if s := Cosine(vecs[1], vecs[len(queries)]); s > 0.32 {
		t.Errorf("expected out-of-scope poem request to score below threshold against refund FAQ, got %.4f", s)
	}
}
