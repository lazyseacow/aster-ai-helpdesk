package ai

import (
	"strings"
	"testing"
)

func TestParseAnswerStreamFull(t *testing.T) {
	raw := "```json\n{\"grounded\":true,\"need_human\":false,\"confidence\":0.88,\"cited_faq_ids\":[\"faq-1\",\"faq-2\"],\"answer\":\"已收到您的问题，将尽快处理。\"}\n```"
	res := parseAnswerStream(raw)
	if res.Grounded == nil || !*res.Grounded {
		t.Fatalf("grounded not parsed: %+v", res)
	}
	if res.NeedHuman == nil || *res.NeedHuman {
		t.Fatalf("need_human not parsed: %+v", res)
	}
	if res.Confidence == nil || *res.Confidence != 0.88 {
		t.Fatalf("confidence not parsed: %+v", res)
	}
	if !res.AnswerStarted || res.Answer != "已收到您的问题，将尽快处理。" {
		t.Fatalf("answer = %q (started=%v)", res.Answer, res.AnswerStarted)
	}
	if !res.CitationsComplete || len(res.CitedFAQIDs) != 2 || res.CitedFAQIDs[0] != "faq-1" || res.CitedFAQIDs[1] != "faq-2" {
		t.Fatalf("citations not parsed: complete=%v ids=%v", res.CitationsComplete, res.CitedFAQIDs)
	}
}

func TestParseAnswerStreamIncrementalAndEscapes(t *testing.T) {
	want := "第一行\n含\"引号\"与\\反斜杠\t制表，中文\u4f60\u597d，以及 emoji 😀"
	raw := `{"grounded":true,"need_human":false,"confidence":0.9,"cited_faq_ids":["faq-1"],"answer":"第一行\n含\"引号\"与\\反斜杠\t制表，中文\u4f60\u597d，以及 emoji \ud83d\ude00"}`

	prev := ""
	for i := 0; i <= len(raw); i++ {
		res := parseAnswerStream(raw[:i])
		if !strings.HasPrefix(res.Answer, prev) {
			t.Fatalf("answer prefix regressed at cut %d: %q -> %q", i, prev, res.Answer)
		}
		prev = res.Answer
		// The decision fields precede answer in the prompt order, so once the
		// answer has started they must already be known.
		if res.AnswerStarted && (res.Grounded == nil || res.NeedHuman == nil || res.Confidence == nil) {
			t.Fatalf("decision fields missing when answer started at cut %d", i)
		}
		if res.AnswerStarted && (!res.CitationsComplete || len(res.CitedFAQIDs) != 1) {
			t.Fatalf("citation decision missing when answer started at cut %d: %+v", i, res)
		}
	}
	if prev != want {
		t.Fatalf("decoded answer = %q, want %q", prev, want)
	}
}

func TestParseAnswerStreamDecisionBeforeAnswer(t *testing.T) {
	// Answer field first (model ignored the requested order): answer is still
	// extracted, decision fields stay unknown until they arrive.
	res := parseAnswerStream(`{"answer":"部分内容","grounded":false`)
	if res.Answer != "部分内容" {
		t.Fatalf("answer = %q", res.Answer)
	}
	if res.Grounded != nil && *res.Grounded {
		t.Fatal("grounded must not be true")
	}
	if res.Confidence != nil || res.NeedHuman != nil {
		t.Fatal("missing fields must stay nil")
	}
}

func TestParseAnswerStreamSkipsNestedValues(t *testing.T) {
	raw := `{"meta":{"note":"} not the end ["},"cited_faq_ids":["faq-1]","faq-2"],"confidence":1,"grounded":true,"need_human":false,"answer":"ok"}`
	res := parseAnswerStream(raw)
	if res.Grounded == nil || !*res.Grounded || res.NeedHuman == nil || *res.NeedHuman {
		t.Fatalf("decision fields wrong: %+v", res)
	}
	if res.Confidence == nil || *res.Confidence != 1 {
		t.Fatalf("confidence wrong: %+v", res.Confidence)
	}
	if res.Answer != "ok" {
		t.Fatalf("answer = %q", res.Answer)
	}
	if !res.CitationsComplete || len(res.CitedFAQIDs) != 2 || res.CitedFAQIDs[0] != "faq-1]" {
		t.Fatalf("quoted citation not parsed: %+v", res)
	}
}
