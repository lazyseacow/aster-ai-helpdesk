package realtime

import (
	"encoding/json"
	"testing"
)

func TestHubPublishSubscribe(t *testing.T) {
	h := NewHub()
	conv := h.Subscribe(ConversationTopic("c1"))
	admin := h.Subscribe(TopicAdmin)
	defer conv.Close()
	defer admin.Close()

	if got := h.SubscriberCount(ConversationTopic("c1")); got != 1 {
		t.Fatalf("subscriber count = %d, want 1", got)
	}

	h.Publish(ConversationTopic("c1"), Event{Type: EventMessage, ConversationID: "c1", Role: "agent"})
	select {
	case ev := <-conv.Events():
		if ev.Type != EventMessage || ev.Role != "agent" || ev.ConversationID != "c1" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	default:
		t.Fatal("expected event on conversation topic")
	}

	select {
	case ev := <-admin.Events():
		t.Fatalf("admin must not receive conversation-only event: %+v", ev)
	default:
	}

	h.Publish(TopicAdmin, Event{Type: EventTickets, ConversationID: "c1"})
	select {
	case ev := <-admin.Events():
		if ev.Type != EventTickets {
			t.Fatalf("unexpected admin event: %+v", ev)
		}
	default:
		t.Fatal("expected event on admin topic")
	}
}

func TestHubCloseAndSlowSubscriber(t *testing.T) {
	h := NewHub()
	sub := h.Subscribe("t")
	// Overflow the buffer; Publish must never block or panic.
	for i := 0; i < subscriberBuffer*3; i++ {
		h.Publish("t", Event{Type: EventStage, Stage: "classify"})
	}
	sub.Close()
	sub.Close() // idempotent
	if got := h.SubscriberCount("t"); got != 0 {
		t.Fatalf("subscriber count after close = %d, want 0", got)
	}
	// Publishing to a topic without subscribers is a no-op.
	h.Publish("t", Event{Type: EventMessage})
	// Closed subscription channel is drained and closed.
	for range sub.Events() {
	}
}

func TestNilHubIsSafe(t *testing.T) {
	var h *Hub
	h.Publish("t", Event{Type: EventMessage})
	if h.SubscriberCount("t") != 0 {
		t.Fatal("nil hub must report zero subscribers")
	}
	h.Close()
}

func TestWireMessageRoundTrip(t *testing.T) {
	h := NewHub()
	sub := h.Subscribe(ConversationTopic("c9"))
	defer sub.Close()

	// Simulate a message arriving from another replica via Redis: it is encoded
	// as a wireMessage, decoded, then handed to local subscribers only.
	payload, err := json.Marshal(wireMessage{
		Topic: ConversationTopic("c9"),
		Event: Event{Type: EventDelta, ConversationID: "c9", Delta: "您好"},
	})
	if err != nil {
		t.Fatal(err)
	}
	var wm wireMessage
	if err := json.Unmarshal(payload, &wm); err != nil {
		t.Fatal(err)
	}
	h.deliverLocal(wm.Topic, wm.Event)

	select {
	case ev := <-sub.Events():
		if ev.Type != EventDelta || ev.Delta != "您好" || ev.ConversationID != "c9" {
			t.Fatalf("unexpected bridged event: %+v", ev)
		}
	default:
		t.Fatal("expected bridged event on local subscriber")
	}
}

func TestRedisHubWithNilClientFallsBackToLocal(t *testing.T) {
	h := NewRedisHub(nil, "")
	sub := h.Subscribe("t")
	defer sub.Close()
	h.Publish("t", Event{Type: EventStage, Stage: "answering"})
	select {
	case ev := <-sub.Events():
		if ev.Stage != "answering" {
			t.Fatalf("unexpected event: %+v", ev)
		}
	default:
		t.Fatal("expected local delivery when Redis is not configured")
	}
	h.Close()
}
