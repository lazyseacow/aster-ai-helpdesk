// Package observability provides dependency-free request correlation and a
// small Prometheus-compatible metrics surface for the API process.
package observability

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type ctxKey string

const requestIDKey ctxKey = "request_id"

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func newRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}

type httpKey struct{ method, route, status string }
type durationKey struct{ method, route string }
type llmKey struct{ engine, operation, outcome string }
type usageKey struct{ engine, operation string }
type stageOutcomeKey struct{ stage, outcome string }
type gaugeKey struct{ queue, state string }
type eventKey struct{ event, label string }

var stageHistogramBuckets = []float64{50, 100, 250, 500, 1000, 2000, 5000, 10000, 30000}

var (
	metricsMu         sync.Mutex
	httpCounts        = map[httpKey]uint64{}
	httpSums          = map[durationKey]float64{}
	httpDurs          = map[durationKey]uint64{}
	llmCounts         = map[llmKey]uint64{}
	handoffs          = map[string]uint64{}
	stageSums         = map[string]float64{}
	stageDurs         = map[string]uint64{}
	stageOutcomes     = map[stageOutcomeKey]uint64{}
	stageBucketCounts = map[string][]uint64{}
	queueGauges       = map[gaugeKey]float64{}
	eventCounters     = map[eventKey]uint64{}
	promptTokens      = map[usageKey]uint64{}
	completionTokens  = map[usageKey]uint64{}
	estimatedCost     = map[usageKey]float64{}
)

type recorder struct {
	http.ResponseWriter
	status int
}

func (r *recorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Middleware injects X-Request-ID, records low-cardinality HTTP metrics and
// leaves the matched ServeMux pattern on the request for audit labels.
func Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimSpace(r.Header.Get("X-Request-ID"))
		if id == "" || len(id) > 128 {
			id = newRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		r = r.WithContext(WithRequestID(r.Context(), id))
		start := time.Now()
		rec := &recorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		route := r.Pattern
		if route == "" {
			route = "unmatched"
		}
		method := r.Method
		if method == "" {
			method = "GET"
		}
		status := strconv.Itoa(rec.status)
		metricsMu.Lock()
		httpCounts[httpKey{method, route, status}]++
		httpSums[durationKey{method, route}] += float64(time.Since(start).Microseconds()) / 1000
		httpDurs[durationKey{method, route}]++
		metricsMu.Unlock()
	})
}

// LLM records model request outcomes using only bounded labels.
func LLM(engine, operation, outcome string) {
	engine = strings.TrimPrefix(engine, "openai:")
	if engine == "" {
		engine = "unknown"
	}
	metricsMu.Lock()
	llmCounts[llmKey{engine, operation, outcome}]++
	metricsMu.Unlock()
}

func Handoff(reason string) {
	if reason == "" {
		reason = "unknown"
	}
	metricsMu.Lock()
	handoffs[reason]++
	metricsMu.Unlock()
}

// Stage records one latency stage and its bounded outcome. Durations are
// milliseconds and exposed both as a summary (backward compatible averages)
// and a true cumulative histogram for quantile/p95 queries.
func Stage(stage string, d time.Duration, outcome string) {
	stage = strings.TrimSpace(stage)
	if stage == "" {
		stage = "unknown"
	}
	if outcome == "" {
		outcome = "unknown"
	}
	ms := float64(d.Microseconds()) / 1000
	if ms < 0 {
		ms = 0
	}
	metricsMu.Lock()
	stageSums[stage] += ms
	stageDurs[stage]++
	stageOutcomes[stageOutcomeKey{stage, outcome}]++
	buckets := stageBucketCounts[stage]
	if buckets == nil {
		buckets = make([]uint64, len(stageHistogramBuckets))
	}
	for i, bound := range stageHistogramBuckets {
		if ms <= bound {
			buckets[i]++
		}
	}
	stageBucketCounts[stage] = buckets
	metricsMu.Unlock()
}

// SetQueueGauge sets the current depth of a bounded background queue. Queue
// and state must be fixed application labels, never IDs or user input.
func SetQueueGauge(queue, state string, value float64) {
	if value < 0 {
		value = 0
	}
	metricsMu.Lock()
	queueGauges[gaugeKey{queue, state}] = value
	metricsMu.Unlock()
}

// IncEvent increments a low-cardinality event counter. Event and label must be
// fixed application labels, never IDs, user input or exception messages.
func IncEvent(event, label string) {
	if event == "" {
		return
	}
	if label == "" {
		label = "unknown"
	}
	metricsMu.Lock()
	eventCounters[eventKey{event, label}]++
	metricsMu.Unlock()
}

// LLMTokens records provider-reported token usage and an optional estimated
// cost. Callers must not pass estimated tokens: zero means the provider did
// not return usage. Unpriced deployments should pass cost zero.
func LLMTokens(engine, operation string, prompt, completion int, costUSD float64) {
	if prompt <= 0 && completion <= 0 {
		return
	}
	engine = strings.TrimPrefix(engine, "openai:")
	if engine == "" {
		engine = "unknown"
	}
	if operation == "" {
		operation = "unknown"
	}
	if prompt < 0 {
		prompt = 0
	}
	if completion < 0 {
		completion = 0
	}
	if costUSD < 0 {
		costUSD = 0
	}
	key := usageKey{engine, operation}
	metricsMu.Lock()
	promptTokens[key] += uint64(prompt)
	completionTokens[key] += uint64(completion)
	estimatedCost[key] += costUSD
	metricsMu.Unlock()
}

func promLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	return v
}

// MetricsText renders the current process metrics in Prometheus text format.
func MetricsText() string {
	metricsMu.Lock()
	defer metricsMu.Unlock()
	var b strings.Builder
	b.WriteString("# TYPE aster_http_requests_total counter\n")
	keys := make([]httpKey, 0, len(httpCounts))
	for k := range httpCounts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return fmt.Sprint(keys[i]) < fmt.Sprint(keys[j])
	})
	for _, k := range keys {
		fmt.Fprintf(&b, "aster_http_requests_total{method=%q,route=%q,status=%q} %d\n", k.method, k.route, k.status, httpCounts[k])
	}
	b.WriteString("# TYPE aster_http_request_duration_ms summary\n")
	dkeys := make([]durationKey, 0, len(httpSums))
	for k := range httpSums {
		dkeys = append(dkeys, k)
	}
	sort.Slice(dkeys, func(i, j int) bool { return fmt.Sprint(dkeys[i]) < fmt.Sprint(dkeys[j]) })
	for _, k := range dkeys {
		fmt.Fprintf(&b, "aster_http_request_duration_ms_sum{method=%q,route=%q} %.3f\n", k.method, k.route, httpSums[k])
		fmt.Fprintf(&b, "aster_http_request_duration_ms_count{method=%q,route=%q} %d\n", k.method, k.route, httpDurs[k])
	}
	b.WriteString("# TYPE aster_llm_requests_total counter\n")
	lkeys := make([]llmKey, 0, len(llmCounts))
	for k := range llmCounts {
		lkeys = append(lkeys, k)
	}
	sort.Slice(lkeys, func(i, j int) bool { return fmt.Sprint(lkeys[i]) < fmt.Sprint(lkeys[j]) })
	for _, k := range lkeys {
		fmt.Fprintf(&b, "aster_llm_requests_total{engine=%q,operation=%q,outcome=%q} %d\n", k.engine, k.operation, k.outcome, llmCounts[k])
	}
	b.WriteString("# TYPE aster_handoffs_total counter\n")
	reasons := make([]string, 0, len(handoffs))
	for k := range handoffs {
		reasons = append(reasons, k)
	}
	sort.Strings(reasons)
	for _, reason := range reasons {
		fmt.Fprintf(&b, "aster_handoffs_total{reason=%q} %d\n", reason, handoffs[reason])
	}
	b.WriteString("# TYPE aster_rag_stage_duration_ms summary\n")
	stages := make([]string, 0, len(stageSums))
	for k := range stageSums {
		stages = append(stages, k)
	}
	sort.Strings(stages)
	for _, stage := range stages {
		fmt.Fprintf(&b, "aster_rag_stage_duration_ms_sum{stage=%q} %.3f\n", stage, stageSums[stage])
		fmt.Fprintf(&b, "aster_rag_stage_duration_ms_count{stage=%q} %d\n", stage, stageDurs[stage])
	}
	b.WriteString("# TYPE aster_rag_stage_histogram_ms histogram\n")
	for _, stage := range stages {
		buckets := stageBucketCounts[stage]
		for i, bound := range stageHistogramBuckets {
			count := uint64(0)
			if i < len(buckets) {
				count = buckets[i]
			}
			fmt.Fprintf(&b, "aster_rag_stage_histogram_ms_bucket{stage=%q,le=%q} %d\n", stage, strconv.FormatFloat(bound, 'f', -1, 64), count)
		}
		fmt.Fprintf(&b, "aster_rag_stage_histogram_ms_bucket{stage=%q,le=%q} %d\n", stage, "+Inf", stageDurs[stage])
		fmt.Fprintf(&b, "aster_rag_stage_histogram_ms_sum{stage=%q} %.3f\n", stage, stageSums[stage])
		fmt.Fprintf(&b, "aster_rag_stage_histogram_ms_count{stage=%q} %d\n", stage, stageDurs[stage])
	}
	b.WriteString("# TYPE aster_rag_stage_total counter\n")
	stageKeys := make([]stageOutcomeKey, 0, len(stageOutcomes))
	for k := range stageOutcomes {
		stageKeys = append(stageKeys, k)
	}
	sort.Slice(stageKeys, func(i, j int) bool { return fmt.Sprint(stageKeys[i]) < fmt.Sprint(stageKeys[j]) })
	for _, k := range stageKeys {
		fmt.Fprintf(&b, "aster_rag_stage_total{stage=%q,outcome=%q} %d\n", k.stage, k.outcome, stageOutcomes[k])
	}
	b.WriteString("# TYPE aster_llm_tokens_total counter\n")
	usageKeys := make([]usageKey, 0, len(promptTokens))
	for k := range promptTokens {
		usageKeys = append(usageKeys, k)
	}
	sort.Slice(usageKeys, func(i, j int) bool { return fmt.Sprint(usageKeys[i]) < fmt.Sprint(usageKeys[j]) })
	for _, k := range usageKeys {
		fmt.Fprintf(&b, "aster_llm_tokens_total{engine=%q,operation=%q,kind=%q} %d\n", k.engine, k.operation, "prompt", promptTokens[k])
		fmt.Fprintf(&b, "aster_llm_tokens_total{engine=%q,operation=%q,kind=%q} %d\n", k.engine, k.operation, "completion", completionTokens[k])
	}
	b.WriteString("# TYPE aster_llm_estimated_cost_usd_total counter\n")
	for _, k := range usageKeys {
		fmt.Fprintf(&b, "aster_llm_estimated_cost_usd_total{engine=%q,operation=%q} %.8f\n", k.engine, k.operation, estimatedCost[k])
	}
	b.WriteString("# TYPE aster_queue_items gauge\n")
	gauges := make([]gaugeKey, 0, len(queueGauges))
	for k := range queueGauges {
		gauges = append(gauges, k)
	}
	sort.Slice(gauges, func(i, j int) bool { return fmt.Sprint(gauges[i]) < fmt.Sprint(gauges[j]) })
	for _, k := range gauges {
		fmt.Fprintf(&b, "aster_queue_items{queue=%q,state=%q} %.0f\n", k.queue, k.state, queueGauges[k])
	}
	b.WriteString("# TYPE aster_events_total counter\n")
	events := make([]eventKey, 0, len(eventCounters))
	for k := range eventCounters {
		events = append(events, k)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].event == events[j].event {
			return events[i].label < events[j].label
		}
		return events[i].event < events[j].event
	})
	for _, k := range events {
		fmt.Fprintf(&b, "aster_events_total{event=%q,label=%q} %d\n", k.event, k.label, eventCounters[k])
	}
	return b.String()
}
