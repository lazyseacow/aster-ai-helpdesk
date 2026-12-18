package conversation

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStreamFingerprintAndTextValidation(t *testing.T) {
	a := streamChannelConfig{ChannelType: "dingtalk", AppID: "id", Secret: "secret"}
	b := streamChannelConfig{ChannelType: "dingtalk", AppID: "id", Secret: "other"}
	if streamFingerprint(a) == streamFingerprint(b) || len(streamFingerprint(a)) != 64 {
		t.Fatal("fingerprint must change with credentials and be a sha256 hex digest")
	}
	if !validStreamText("hello") || validStreamText("") || validStreamText(strings.Repeat("a", 5001)) {
		t.Fatal("stream text validation boundaries are wrong")
	}
}

func TestStreamManagerStopAllCancelsWorkers(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := newChannelStreamManager(nil)
	m.workers["one"] = streamWorkerState{fingerprint: "fp", cancel: cancel}
	m.stopAll()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stopAll did not cancel worker context")
	}
	if len(m.workers) != 0 {
		t.Fatalf("expected no workers after stopAll, got %d", len(m.workers))
	}
}
