package conversation

import (
	"strings"
	"sync"
	"time"

	"aster-ai-helpdesk/internal/platform/realtime"
)

const (
	// deltaFlushChars / deltaFlushInterval bound how often streamed answer text
	// is pushed: fast token streams are batched into ~24-rune frames or one
	// frame per 60ms, slow streams flush every token immediately.
	deltaFlushChars    = 24
	deltaFlushInterval = 60 * time.Millisecond
)

// deltaEmitter coalesces streamed answer fragments so SSE subscribers (and the
// Redis Pub/Sub fan-out) receive a bounded number of frames per second instead
// of one frame per model token.
type deltaEmitter struct {
	hub    *realtime.Hub
	convID string
	start  time.Time

	mu    sync.Mutex
	buf   strings.Builder
	last  time.Time
	first time.Duration // time from start to first emitted frame, -1 until emitted
}

func newDeltaEmitter(hub *realtime.Hub, convID string) *deltaEmitter {
	now := time.Now()
	return &deltaEmitter{hub: hub, convID: convID, start: now, last: now, first: -1}
}

// Add appends a fragment and flushes when the batch is large enough or old enough.
func (d *deltaEmitter) Add(delta string) {
	if delta == "" {
		return
	}
	d.mu.Lock()
	d.buf.WriteString(delta)
	if d.buf.Len() >= deltaFlushChars || time.Since(d.last) >= deltaFlushInterval {
		d.flushLocked()
	}
	d.mu.Unlock()
}

// Flush publishes any buffered text; call once the model stream finishes.
func (d *deltaEmitter) Flush() {
	d.mu.Lock()
	d.flushLocked()
	d.mu.Unlock()
}

// TimeToFirst reports how long the first delta took to be emitted, or -1.
func (d *deltaEmitter) TimeToFirst() time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.first
}

func (d *deltaEmitter) flushLocked() {
	if d.buf.Len() == 0 {
		return
	}
	text := d.buf.String()
	d.buf.Reset()
	d.last = time.Now()
	if d.first < 0 {
		d.first = d.last.Sub(d.start)
	}
	d.hub.Publish(realtime.ConversationTopic(d.convID), realtime.Event{
		Type:           realtime.EventDelta,
		ConversationID: d.convID,
		Delta:          text,
	})
}
