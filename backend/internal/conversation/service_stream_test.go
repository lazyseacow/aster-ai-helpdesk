package conversation

import (
	"strings"
	"testing"
	"time"

	"aster-ai-helpdesk/internal/platform/realtime"
)

func TestDeltaEmitterCoalescesAndFlushes(t *testing.T) {
	hub := realtime.NewHub()
	sub := hub.Subscribe(realtime.ConversationTopic("conv-1"))
	defer sub.Close()

	em := newDeltaEmitter(hub, "conv-1")
	if got := em.TimeToFirst(); got != -1 {
		t.Fatalf("TimeToFirst before any delta = %v, want -1", got)
	}
	parts := []string{"您好，", "已收到您的问题，", "请按照页面提示提交相关信息，", "我们会在 3 个工作日内处理。"}
	for _, p := range parts {
		em.Add(p)
	}
	em.Flush()

	var got strings.Builder
	frames := 0
	for {
		select {
		case ev := <-sub.Events():
			if ev.Type != realtime.EventDelta || ev.ConversationID != "conv-1" {
				t.Fatalf("unexpected event: %+v", ev)
			}
			frames++
			got.WriteString(ev.Delta)
		default:
			goto drained
		}
	}
drained:
	if got.String() != strings.Join(parts, "") {
		t.Fatalf("reassembled delta = %q", got.String())
	}
	if frames == 0 || frames >= len(parts) {
		t.Fatalf("expected coalesced frames (1..%d), got %d", len(parts)-1, frames)
	}
	if d := em.TimeToFirst(); d < 0 || d > time.Second {
		t.Fatalf("unexpected TimeToFirst: %v", d)
	}
	// Flushing an empty buffer is a no-op.
	em.Flush()
	select {
	case ev := <-sub.Events():
		t.Fatalf("unexpected extra event: %+v", ev)
	default:
	}
}
