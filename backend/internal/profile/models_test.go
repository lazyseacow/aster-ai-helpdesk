package profile

import (
	"strings"
	"testing"
)

func TestDefaultProfileIsValidAndDomainNeutral(t *testing.T) {
	p, err := NormalizeAndValidate(Default())
	if err != nil {
		t.Fatalf("default profile must validate: %v", err)
	}
	if len(p.Intents) < 2 || len(p.Categories) < 2 {
		t.Fatal("default profile must expose configurable intents and categories")
	}
	if !ValidSlug("question") || ValidSlug("Question") || ValidSlug("含中文") {
		t.Fatal("slug validation should be lowercase ASCII bounded")
	}
}

func TestCustomProfileValidation(t *testing.T) {
	p := Default()
	p.Intents = []IntentDef{{Key: "repair", Label: "报修", Description: "设施报修"}}
	p.Categories = []CategoryDef{{Key: "general", Label: "综合"}}
	if _, err := NormalizeAndValidate(p); err == nil {
		t.Fatal("profile without other intent must be rejected")
	}
	p.Intents = append(p.Intents, IntentDef{Key: "other", Label: "其他"})
	p.Categories = []CategoryDef{{Key: "general", Label: "综合"}, {Key: "building", Label: "物业知识"}}
	if _, err := NormalizeAndValidate(p); err != nil {
		t.Fatalf("valid custom profile rejected: %v", err)
	}
}

func TestRevisionNoteIsBounded(t *testing.T) {
	note, err := normalizeRevisionNote("  上线新版退货意图  ")
	if err != nil || note != "上线新版退货意图" {
		t.Fatalf("normalizeRevisionNote = %q, %v", note, err)
	}
	if _, err := normalizeRevisionNote(strings.Repeat("长", 201)); err == nil {
		t.Fatal("201-rune revision note must be rejected")
	}
	if _, err := normalizeRevisionNote(strings.Repeat("长", 200)); err != nil {
		t.Fatalf("200-rune revision note must be accepted: %v", err)
	}
}
