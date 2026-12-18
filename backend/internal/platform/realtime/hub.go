// Package realtime provides a lightweight publish/subscribe hub used to push
// conversation updates to connected clients over SSE. It replaces multi-second
// polling for human-handoff conversations: the customer and the agent see new
// messages within one network round trip.
//
// When constructed with NewRedisHub the hub bridges through Redis Pub/Sub so
// several API replicas fan events out to each other's SSE subscribers; the
// local subscriber map stays the single delivery point. If Redis is
// unreachable, publishing degrades to in-process delivery so a single replica
// keeps working (clients also keep a safety-net poll).
//
// Publishing never blocks on slow subscribers: a subscriber whose buffer is
// full simply drops the notification and converges on the next event or the
// client's safety-net poll.
package realtime

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// DefaultChannel is the Redis Pub/Sub channel used for cross-instance fan-out.
const DefaultChannel = "aster:realtime"

// Topic names used by the application.
const (
	TopicAdmin = "admin"
)

// AdminTopic returns the workspace-scoped admin queue topic.
func AdminTopic(workspaceID string) string {
	if workspaceID == "" {
		return TopicAdmin
	}
	return "admin:" + workspaceID
}

// ConversationTopic returns the topic a conversation's viewers subscribe to.
func ConversationTopic(conversationID string) string { return "conv:" + conversationID }

// Event types pushed to subscribers.
const (
	EventReady        = "ready"        // sent once when a stream is established
	EventStage        = "stage"        // AI pipeline progress for the conversation being answered
	EventDelta        = "delta"        // incremental streamed answer text
	EventMessage      = "message"      // a new message was appended to a conversation
	EventConversation = "conversation" // conversation status/intent/rating changed
	EventTickets      = "tickets"      // admin queue: a handoff ticket changed
)

// Event is the JSON payload streamed to clients.
type Event struct {
	Type           string `json:"type"`
	ConversationID string `json:"conversation_id,omitempty"`
	Role           string `json:"role,omitempty"`
	Stage          string `json:"stage,omitempty"`
	Delta          string `json:"delta,omitempty"`
}

type wireMessage struct {
	Topic string `json:"topic"`
	Event Event  `json:"event"`
}

const subscriberBuffer = 32

// Hub fans events out to subscribers by topic.
type Hub struct {
	mu   sync.RWMutex
	subs map[string]map[*Subscription]struct{}

	// Redis Pub/Sub bridge (nil for a purely in-process hub).
	pub        *redis.Client
	ps         *redis.PubSub
	channel    string
	pubTimeout time.Duration
	done       chan struct{}
	closeOnce  sync.Once
}

// Subscription receives events for the topics it was created with.
type Subscription struct {
	hub    *Hub
	ch     chan Event
	topics []string
	once   sync.Once
}

// NewHub creates a purely in-process hub (used by unit tests and when Redis is
// not configured).
func NewHub() *Hub {
	return &Hub{subs: make(map[string]map[*Subscription]struct{})}
}

// NewRedisHub creates a hub that publishes and subscribes through Redis
// Pub/Sub so events reach subscribers connected to any API replica. rdb is
// used for the subscription (go-redis reconnects automatically); a dedicated
// short-timeout client is derived for publishing so a Redis outage can never
// stall the chat pipeline. Passing a nil client yields an in-process hub.
func NewRedisHub(rdb *redis.Client, channel string) *Hub {
	h := NewHub()
	if rdb == nil {
		return h
	}
	if channel == "" {
		channel = DefaultChannel
	}
	h.channel = channel
	h.pubTimeout = 300 * time.Millisecond
	h.done = make(chan struct{})

	opts := *rdb.Options()
	opts.DialTimeout = 400 * time.Millisecond
	opts.WriteTimeout = 400 * time.Millisecond
	opts.ReadTimeout = 400 * time.Millisecond
	opts.MaxRetries = 1
	opts.PoolSize = 4
	h.pub = redis.NewClient(&opts)

	h.ps = rdb.Subscribe(context.Background(), channel)
	go h.consume()
	return h
}

// consume reads cross-instance messages from Redis and delivers them to local
// subscribers. go-redis keeps the subscription alive across reconnects.
func (h *Hub) consume() {
	ch := h.ps.Channel()
	for {
		select {
		case <-h.done:
			return
		case msg, ok := <-ch:
			if !ok {
				return
			}
			var wm wireMessage
			if err := json.Unmarshal([]byte(msg.Payload), &wm); err != nil {
				continue
			}
			h.deliverLocal(wm.Topic, wm.Event)
		}
	}
}

// Subscribe registers a subscriber for the given topics.
func (h *Hub) Subscribe(topics ...string) *Subscription {
	s := &Subscription{hub: h, ch: make(chan Event, subscriberBuffer), topics: topics}
	h.mu.Lock()
	for _, t := range topics {
		set := h.subs[t]
		if set == nil {
			set = make(map[*Subscription]struct{})
			h.subs[t] = set
		}
		set[s] = struct{}{}
	}
	h.mu.Unlock()
	return s
}

// Events returns the channel carrying events for this subscription.
func (s *Subscription) Events() <-chan Event { return s.ch }

// Close unregisters the subscription. It is safe to call more than once.
func (s *Subscription) Close() {
	s.once.Do(func() {
		h := s.hub
		h.mu.Lock()
		for _, t := range s.topics {
			if set := h.subs[t]; set != nil {
				delete(set, s)
				if len(set) == 0 {
					delete(h.subs, t)
				}
			}
		}
		h.mu.Unlock()
		close(s.ch)
	})
}

// Publish fans ev out to every subscriber of topic, on this replica and (when
// the Redis bridge is active) on every other replica. It never blocks on
// subscribers or on Redis being unavailable.
func (h *Hub) Publish(topic string, ev Event) {
	if h == nil {
		return
	}
	if h.pub == nil {
		h.deliverLocal(topic, ev)
		return
	}
	payload, err := json.Marshal(wireMessage{Topic: topic, Event: ev})
	if err != nil {
		h.deliverLocal(topic, ev)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), h.pubTimeout)
	err = h.pub.Publish(ctx, h.channel, payload).Err()
	cancel()
	if err != nil {
		// Redis unavailable: deliver in-process so this replica's clients stay live.
		h.deliverLocal(topic, ev)
	}
}

// deliverLocal hands ev to local subscribers of topic without going through Redis.
func (h *Hub) deliverLocal(topic string, ev Event) {
	h.mu.RLock()
	set := h.subs[topic]
	if len(set) == 0 {
		h.mu.RUnlock()
		return
	}
	for s := range set {
		select {
		case s.ch <- ev:
		default:
			// Slow subscriber: drop this notification. The client refreshes on
			// the next event and falls back to a periodic safety poll.
		}
	}
	h.mu.RUnlock()
}

// SubscriberCount reports how many local subscribers are attached to a topic.
func (h *Hub) SubscriberCount(topic string) int {
	if h == nil {
		return 0
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.subs[topic])
}

// Close releases the Redis connections used by the bridge.
func (h *Hub) Close() {
	if h == nil {
		return
	}
	h.closeOnce.Do(func() {
		if h.done != nil {
			close(h.done)
		}
		if h.ps != nil {
			_ = h.ps.Close()
		}
		if h.pub != nil {
			_ = h.pub.Close()
		}
	})
}
