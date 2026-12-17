package conversation

import (
	"context"
	"fmt"
	"strings"
	"time"
)

type AdminConvFilter struct {
	Intent   string
	Status   string
	Rating   string
	Query    string
	From     *time.Time
	To       *time.Time
	Page     int
	PageSize int
}

var intentOrder = []string{"refund", "order_query", "tech_support", "other"}

func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(strings.TrimSpace(q)) + "%"
}

func (s *Repository) AdminListConversations(ctx context.Context, f AdminConvFilter) ([]ConversationSummary, int, error) {
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PageSize <= 0 || f.PageSize > 100 {
		f.PageSize = 15
	}
	conds := []string{`EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)`}
	args := make([]any, 0, 8)
	add := func(cond string, val any) {
		args = append(args, val)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if f.Intent != "" {
		add("c.intent = $%d", f.Intent)
	}
	if f.Status != "" {
		add("c.status = $%d", f.Status)
	}
	switch f.Rating {
	case "good":
		conds = append(conds, "r.score >= 4")
	case "bad":
		conds = append(conds, "r.score <= 3")
	case "unrated":
		conds = append(conds, "r.id IS NULL")
	case "rated":
		conds = append(conds, "r.id IS NOT NULL")
	case "5", "4", "3", "2", "1":
		add("r.score = $%d", int(f.Rating[0]-'0'))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		args = append(args, likePattern(q))
		n := len(args)
		conds = append(conds, fmt.Sprintf(`(c.title ILIKE $%d OR u.name ILIKE $%d OR COALESCE(u.email, '') ILIKE $%d
			OR EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id AND m.content ILIKE $%d))`, n, n, n, n))
	}
	if f.From != nil {
		add("c.created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("c.created_at < $%d", *f.To)
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	var total int
	if err := s.db.Pool().QueryRow(ctx, `SELECT COUNT(*)`+summaryFrom+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, f.PageSize, (f.Page-1)*f.PageSize)
	query := `SELECT ` + summaryCols + summaryFrom + where +
		fmt.Sprintf(` ORDER BY c.updated_at DESC, c.id DESC LIMIT $%d OFFSET $%d`, len(args)-1, len(args))
	rows, err := s.db.Pool().Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]ConversationSummary, 0, f.PageSize)
	for rows.Next() {
		x, err := scanSummary(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}
