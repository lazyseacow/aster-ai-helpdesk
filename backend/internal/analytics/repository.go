package analytics

import (
	"context"
	"fmt"
	"math"
	"sort"
	"time"

	"aster-ai-helpdesk/internal/conversation"
	"aster-ai-helpdesk/internal/platform/database"
)

// ConversationLister is the public conversation read the analytics module
// needs for recent-conversation widgets.
type ConversationLister interface {
	AdminListConversations(ctx context.Context, f conversation.AdminConvFilter) ([]conversation.ConversationSummary, int, error)
}

type Repository struct {
	db            *database.DB
	conversations ConversationLister
}

func NewRepository(db *database.DB, conversations ConversationLister) *Repository {
	return &Repository{db: db, conversations: conversations}
}

func (s *Repository) count(ctx context.Context, query string, args ...any) (int, error) {
	var n int
	err := s.db.Pool(ctx).QueryRow(ctx, query, args...).Scan(&n)
	return n, err
}

func (s *Repository) buildTrend(ctx context.Context, days int, loc *time.Location) ([]TrendPoint, error) {
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := today.AddDate(0, 0, -(days - 1))
	tz := loc.String()

	points := make([]TrendPoint, days)
	index := make(map[string]int, days)
	for i := 0; i < days; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		points[i] = TrendPoint{Date: d}
		index[d] = i
	}

	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE $1, 'YYYY-MM-DD'), COUNT(*)
		FROM conversations
		WHERE created_at >= $2 AND EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = conversations.id)
		GROUP BY 1`, tz, start)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[day]; ok {
			points[i].Conversations = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.Pool(ctx).Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE $1, 'YYYY-MM-DD'), COUNT(*)
		FROM handoff_tickets WHERE created_at >= $2 GROUP BY 1`, tz, start)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var n int
		if err := rows.Scan(&day, &n); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[day]; ok {
			points[i].Handoffs = n
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = s.db.Pool(ctx).Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE $1, 'YYYY-MM-DD'), COUNT(*), COALESCE(AVG(score), 0),
		       COUNT(*) FILTER (WHERE score >= 4)
		FROM ratings WHERE created_at >= $2 GROUP BY 1`, tz, start)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var day string
		var n, good int
		var avg float64
		if err := rows.Scan(&day, &n, &avg, &good); err != nil {
			rows.Close()
			return nil, err
		}
		if i, ok := index[day]; ok {
			points[i].Ratings = n
			points[i].AvgRating = avg
			points[i].GoodRatings = good
		}
	}
	rows.Close()
	return points, rows.Err()
}

func (s *Repository) GetOverview(ctx context.Context, days int, loc *time.Location) (Overview, error) {
	if days <= 0 || days > 90 {
		days = 14
	}
	ov := Overview{RangeDays: days}
	t := &ov.Totals

	var err error
	if t.Conversations, err = s.count(ctx, `SELECT COUNT(*) FROM conversations c WHERE EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)`); err != nil {
		return ov, err
	}
	if t.Messages, err = s.count(ctx, `SELECT COUNT(*) FROM messages`); err != nil {
		return ov, err
	}
	if t.Customers, err = s.count(ctx, `SELECT COUNT(*) FROM users WHERE role = 'customer'`); err != nil {
		return ov, err
	}
	if t.FAQs, err = s.count(ctx, `SELECT COUNT(*) FROM faqs
		WHERE is_active = TRUE AND (valid_until IS NULL OR valid_until > now())`); err != nil {
		return ov, err
	}
	now := time.Now().In(loc)
	startOfToday := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	if t.TodayConvs, err = s.count(ctx, `
		SELECT COUNT(*) FROM conversations c
		WHERE c.created_at >= $1 AND EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)`, startOfToday); err != nil {
		return ov, err
	}
	if t.HandoffCount, err = s.count(ctx, `SELECT COUNT(*) FROM conversations c WHERE EXISTS (SELECT 1 FROM handoff_tickets t WHERE t.conversation_id = c.id)`); err != nil {
		return ov, err
	}
	t.AutoResolvedCount = t.Conversations - t.HandoffCount
	if t.Conversations > 0 {
		t.AutoResolveRate = float64(t.AutoResolvedCount) / float64(t.Conversations)
		t.HandoffRate = float64(t.HandoffCount) / float64(t.Conversations)
	}
	var avg *float64
	if err := s.db.Pool(ctx).QueryRow(ctx, `SELECT AVG(score) FROM ratings`).Scan(&avg); err != nil {
		return ov, err
	}
	if avg != nil {
		t.AvgRating = *avg
	}
	if t.RatingCount, err = s.count(ctx, `SELECT COUNT(*) FROM ratings`); err != nil {
		return ov, err
	}
	if t.GoodRatingCount, err = s.count(ctx, `SELECT COUNT(*) FROM ratings WHERE score >= 4`); err != nil {
		return ov, err
	}
	if t.RatingCount > 0 {
		t.SatisfactionRate = float64(t.GoodRatingCount) / float64(t.RatingCount)
	}
	if t.PendingHandoffs, err = s.count(ctx, `SELECT COUNT(*) FROM handoff_tickets WHERE status = 'waiting'`); err != nil {
		return ov, err
	}
	if t.ActiveHandoffs, err = s.count(ctx, `SELECT COUNT(*) FROM handoff_tickets WHERE status = 'active'`); err != nil {
		return ov, err
	}

	if ov.Trend, err = s.buildTrend(ctx, days, loc); err != nil {
		return ov, err
	}

	intentStats, err := s.intentStats(ctx)
	if err != nil {
		return ov, err
	}
	ov.IntentDistribution = intentStats

	dist, err := s.ratingDistribution(ctx)
	if err != nil {
		return ov, err
	}
	ov.RatingDistribution = dist

	statusRows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT c.status, COUNT(*) FROM conversations c
		WHERE EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id) GROUP BY c.status`)
	if err != nil {
		return ov, err
	}
	statusMap := map[string]int{"active": 0, "handoff_pending": 0, "human": 0, "resolved": 0}
	for statusRows.Next() {
		var k string
		var n int
		if err := statusRows.Scan(&k, &n); err != nil {
			statusRows.Close()
			return ov, err
		}
		statusMap[k] = n
	}
	statusRows.Close()
	if err := statusRows.Err(); err != nil {
		return ov, err
	}
	for _, k := range []string{"active", "handoff_pending", "human", "resolved"} {
		ov.StatusDistribution = append(ov.StatusDistribution, CountStat{Key: k, Count: statusMap[k]})
	}

	recent, _, err := s.conversations.AdminListConversations(ctx, conversation.AdminConvFilter{Page: 1, PageSize: 6})
	if err != nil {
		return ov, err
	}
	ov.RecentConversations = recent
	return ov, nil
}

func (s *Repository) intentStats(ctx context.Context) ([]IntentStat, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT c.intent, COUNT(DISTINCT c.id),
		       COALESCE(AVG(r.score), 0), COUNT(r.id),
		       COUNT(r.id) FILTER (WHERE r.score >= 4),
		       COUNT(DISTINCT t.id)
		FROM conversations c
		LEFT JOIN ratings r ON r.conversation_id = c.id
		LEFT JOIN handoff_tickets t ON t.conversation_id = c.id
		WHERE EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)
		GROUP BY c.intent`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byIntent := make(map[string]IntentStat)
	for rows.Next() {
		var st IntentStat
		if err := rows.Scan(&st.Intent, &st.Count, &st.AvgRating, &st.Ratings, &st.GoodRatings, &st.Handoffs); err != nil {
			return nil, err
		}
		if st.Ratings > 0 {
			st.SatisfactionRate = float64(st.GoodRatings) / float64(st.Ratings)
		}
		byIntent[st.Intent] = st
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]IntentStat, 0, len(byIntent))
	for _, st := range byIntent {
		out = append(out, st)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Intent < out[j].Intent
	})
	return out, nil
}

func (s *Repository) ratingDistribution(ctx context.Context) ([]CountStat, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT score, COUNT(*) FROM ratings GROUP BY score`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := map[int]int{}
	for rows.Next() {
		var score, n int
		if err := rows.Scan(&score, &n); err != nil {
			return nil, err
		}
		m[score] = n
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]CountStat, 0, 5)
	for score := 5; score >= 1; score-- {
		out = append(out, CountStat{Key: fmt.Sprintf("%d", score), Count: m[score]})
	}
	return out, nil
}

func (s *Repository) GetSatisfaction(ctx context.Context, days int, loc *time.Location) (SatisfactionOverview, error) {
	if days <= 0 || days > 90 {
		days = 30
	}
	res := SatisfactionOverview{RangeDays: days}
	var avg *float64
	if err := s.db.Pool(ctx).QueryRow(ctx, `SELECT AVG(score) FROM ratings`).Scan(&avg); err != nil {
		return res, err
	}
	if avg != nil {
		res.AvgRating = *avg
	}
	var err error
	if res.RatingCount, err = s.count(ctx, `SELECT COUNT(*) FROM ratings`); err != nil {
		return res, err
	}
	if res.GoodRatingCount, err = s.count(ctx, `SELECT COUNT(*) FROM ratings WHERE score >= 4`); err != nil {
		return res, err
	}
	res.BadRatingCount = res.RatingCount - res.GoodRatingCount
	if res.RatingCount > 0 {
		res.SatisfactionRate = float64(res.GoodRatingCount) / float64(res.RatingCount)
	}
	if res.TotalConversations, err = s.count(ctx, `SELECT COUNT(*) FROM conversations c WHERE EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)`); err != nil {
		return res, err
	}
	res.RatedConversations = res.RatingCount
	if res.TotalConversations > 0 {
		res.CoverageRate = float64(res.RatedConversations) / float64(res.TotalConversations)
	}
	if res.Trend, err = s.buildTrend(ctx, days, loc); err != nil {
		return res, err
	}
	if res.Distribution, err = s.ratingDistribution(ctx); err != nil {
		return res, err
	}
	if res.ByIntent, err = s.intentStats(ctx); err != nil {
		return res, err
	}

	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT r.id::text, r.conversation_id::text, c.title, c.intent, u.name, r.score, r.comment, r.created_at
		FROM ratings r
		JOIN conversations c ON c.id = r.conversation_id
		JOIN users u ON u.id = r.user_id
		ORDER BY r.created_at DESC LIMIT 12`)
	if err != nil {
		return res, err
	}
	defer rows.Close()
	res.RecentComments = make([]RatingComment, 0, 12)
	for rows.Next() {
		var rc RatingComment
		if err := rows.Scan(&rc.ID, &rc.ConversationID, &rc.ConversationTitle, &rc.Intent, &rc.UserName, &rc.Score, &rc.Comment, &rc.CreatedAt); err != nil {
			return res, err
		}
		res.RecentComments = append(res.RecentComments, rc)
	}
	return res, rows.Err()
}

// GetUsage aggregates provider-reported tokens, estimated cost and stage
// timings persisted on model-backed messages. Zero-token demo calls still
// count as model messages; missing usage is never synthesized.
func (s *Repository) GetUsage(ctx context.Context, days int, loc *time.Location) (UsageOverview, error) {
	if days <= 0 || days > 90 {
		days = 14
	}
	now := time.Now().In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	start := today.AddDate(0, 0, -(days - 1))
	end := today.AddDate(0, 0, 1)
	res := UsageOverview{RangeDays: days, Daily: make([]UsageDay, days), Models: []ModelUsage{}}
	for i := 0; i < days; i++ {
		res.Daily[i] = UsageDay{Date: start.AddDate(0, 0, i).Format("2006-01-02")}
	}
	const modelFilter = `(model <> '' OR prompt_tokens > 0 OR completion_tokens > 0)`
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT COUNT(*), COALESCE(SUM(prompt_tokens), 0), COALESCE(SUM(completion_tokens), 0),
		       COALESCE(SUM(total_tokens), 0), COALESCE(SUM(estimated_cost_usd), 0),
		       COALESCE(AVG((stage_timings->>'first_token_ms')::double precision)
		           FILTER (WHERE (stage_timings->>'first_token_ms')::double precision > 0), 0),
		       COALESCE(AVG((stage_timings->>'answer_ms')::double precision)
		           FILTER (WHERE (stage_timings->>'answer_ms')::double precision > 0), 0)
		FROM messages
		WHERE created_at >= $1 AND created_at < $2 AND `+modelFilter, start, end).
		Scan(&res.ModelMessages, &res.PromptTokens, &res.CompletionTokens, &res.TotalTokens,
			&res.EstimatedCostUSD, &res.AvgFirstTokenMs, &res.AvgAnswerMs)
	if err != nil {
		return res, err
	}
	res.EstimatedCostUSD = roundUsage(res.EstimatedCostUSD)
	res.AvgFirstTokenMs = roundUsage(res.AvgFirstTokenMs)
	res.AvgAnswerMs = roundUsage(res.AvgAnswerMs)
	index := make(map[string]int, days)
	for i := range res.Daily {
		index[res.Daily[i].Date] = i
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT to_char(created_at AT TIME ZONE $1, 'YYYY-MM-DD'), COUNT(*),
		       COALESCE(SUM(prompt_tokens), 0), COALESCE(SUM(completion_tokens), 0),
		       COALESCE(SUM(total_tokens), 0), COALESCE(SUM(estimated_cost_usd), 0)
		FROM messages
		WHERE created_at >= $2 AND created_at < $3 AND `+modelFilter+`
		GROUP BY 1`, loc.String(), start, end)
	if err != nil {
		return res, err
	}
	for rows.Next() {
		var day string
		var point UsageDay
		if err := rows.Scan(&day, &point.ModelMessages, &point.PromptTokens, &point.CompletionTokens,
			&point.TotalTokens, &point.EstimatedCostUSD); err != nil {
			rows.Close()
			return res, err
		}
		if i, ok := index[day]; ok {
			point.Date = day
			point.EstimatedCostUSD = roundUsage(point.EstimatedCostUSD)
			res.Daily[i] = point
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return res, err
	}
	modelRows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT COALESCE(NULLIF(model, ''), 'unknown'), COUNT(*),
		       COALESCE(SUM(prompt_tokens), 0), COALESCE(SUM(completion_tokens), 0),
		       COALESCE(SUM(total_tokens), 0), COALESCE(SUM(estimated_cost_usd), 0)
		FROM messages
		WHERE created_at >= $1 AND created_at < $2 AND `+modelFilter+`
		GROUP BY 1 ORDER BY SUM(total_tokens) DESC, COUNT(*) DESC LIMIT 20`, start, end)
	if err != nil {
		return res, err
	}
	defer modelRows.Close()
	for modelRows.Next() {
		var m ModelUsage
		if err := modelRows.Scan(&m.Model, &m.ModelMessages, &m.PromptTokens, &m.CompletionTokens,
			&m.TotalTokens, &m.EstimatedCostUSD); err != nil {
			return res, err
		}
		m.EstimatedCostUSD = roundUsage(m.EstimatedCostUSD)
		res.Models = append(res.Models, m)
	}
	return res, modelRows.Err()
}

func roundUsage(v float64) float64 {
	return math.Round(v*1e8) / 1e8
}
