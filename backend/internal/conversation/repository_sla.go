package conversation

import (
	"context"
	"time"
)

type SLABreach struct {
	TicketID       string
	ConversationID string
	Reason         string
	TeamID         string
	Stage          string
	DueAt          time.Time
	NotifiedAt     time.Time
}

// ClaimSLABreaches atomically marks newly overdue first-response/resolution
// stages so a ticket is notified at most once per stage. SKIP LOCKED lets
// multiple API replicas poll without handing the same breach to two workers.
func (s *Repository) ClaimSLABreaches(ctx context.Context, limit int) ([]SLABreach, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		WITH candidate AS (
			SELECT t.id,
				(t.first_response_breach_notified_at IS NULL
				 AND t.first_response_due_at IS NOT NULL AND t.first_response_due_at < now()
				 AND (t.first_response_at IS NULL OR t.first_response_at > t.first_response_due_at)) AS new_first,
				(t.resolution_breach_notified_at IS NULL
				 AND t.resolution_due_at IS NOT NULL AND t.resolution_due_at < now()
				 AND (t.resolved_at IS NULL OR t.resolved_at > t.resolution_due_at)) AS new_res
			FROM handoff_tickets t
			WHERE t.status IN ('waiting', 'active') AND (
				(t.first_response_breach_notified_at IS NULL
				 AND t.first_response_due_at IS NOT NULL AND t.first_response_due_at < now()
				 AND (t.first_response_at IS NULL OR t.first_response_at > t.first_response_due_at))
				OR
				(t.resolution_breach_notified_at IS NULL
				 AND t.resolution_due_at IS NOT NULL AND t.resolution_due_at < now()
				 AND (t.resolved_at IS NULL OR t.resolved_at > t.resolution_due_at))
			)
			ORDER BY t.id LIMIT $1 FOR UPDATE SKIP LOCKED
		)
		UPDATE handoff_tickets t
		SET first_response_breach_notified_at = CASE WHEN c.new_first THEN now() ELSE t.first_response_breach_notified_at END,
		    resolution_breach_notified_at = CASE WHEN c.new_res THEN now() ELSE t.resolution_breach_notified_at END,
		    updated_at = now()
		FROM candidate c WHERE t.id = c.id
		RETURNING t.id::text, t.conversation_id::text, t.reason, COALESCE(t.team_id::text, ''),
		          c.new_first, c.new_res, t.first_response_due_at, t.resolution_due_at, now()`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SLABreach, 0, 8)
	for rows.Next() {
		var id, convID, reason, teamID string
		var newFirst, newRes bool
		var firstDue, resDue *time.Time
		var now time.Time
		if err := rows.Scan(&id, &convID, &reason, &teamID, &newFirst, &newRes, &firstDue, &resDue, &now); err != nil {
			return nil, err
		}
		base := SLABreach{TicketID: id, ConversationID: convID, Reason: reason, TeamID: teamID, NotifiedAt: now}
		if newFirst && firstDue != nil {
			b := base
			b.Stage, b.DueAt = "first_response", *firstDue
			out = append(out, b)
		}
		if newRes && resDue != nil {
			b := base
			b.Stage, b.DueAt = "resolution", *resDue
			out = append(out, b)
		}
	}
	return out, rows.Err()
}

func (s *Repository) ResetSLANotified(ctx context.Context, ticketID, stage string) error {
	if stage == "first_response" {
		_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE handoff_tickets SET first_response_breach_notified_at = NULL WHERE id = $1::uuid`, ticketID)
		return err
	}
	_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE handoff_tickets SET resolution_breach_notified_at = NULL WHERE id = $1::uuid`, ticketID)
	return err
}

// SLAOverdueCounts returns process-wide operator gauges for unresolved SLA
// stages. It deliberately uses the bypass pool (no tenant label in metrics).
func (s *Repository) SLAOverdueCounts(ctx context.Context) (firstResponse, resolution int, err error) {
	err = s.db.System(ctx).QueryRow(ctx, `
		SELECT
			COUNT(*) FILTER (WHERE status IN ('waiting','active') AND first_response_due_at IS NOT NULL AND first_response_due_at < now()
				AND (first_response_at IS NULL OR first_response_at > first_response_due_at)),
			COUNT(*) FILTER (WHERE status IN ('waiting','active') AND resolution_due_at IS NOT NULL AND resolution_due_at < now()
				AND (resolved_at IS NULL OR resolved_at > resolution_due_at))
		FROM handoff_tickets`).Scan(&firstResponse, &resolution)
	return
}
