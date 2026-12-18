package conversation

import (
	"context"
	"log"
	"time"

	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/observability"
)

// StartSLAWorker periodically scans every workspace for newly overdue SLA
// stages and enqueues one sla.breached webhook event per ticket/stage.
func (s *Handler) StartSLAWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if s.events == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.ProcessSLABreaches(ctx)
			}
		}
	}()
}

func (s *Handler) ProcessSLABreaches(ctx context.Context) {
	if s.events == nil {
		return
	}
	workspaces, err := s.store.db.WorkspaceIDs(ctx)
	if err != nil {
		log.Printf("[sla] list workspaces: %v", err)
		return
	}
	for _, wsID := range workspaces {
		wsCtx := database.WithWorkspace(ctx, wsID)
		for pass := 0; pass < 5; pass++ {
			items, err := s.store.ClaimSLABreaches(wsCtx, 50)
			if err != nil {
				log.Printf("[sla] ws=%s claim: %v", wsID, err)
				break
			}
			if len(items) == 0 {
				break
			}
			for _, item := range items {
				payload := map[string]any{
					"ticket_id": item.TicketID, "conversation_id": item.ConversationID,
					"reason": item.Reason, "team_id": item.TeamID, "stage": item.Stage,
					"due_at": item.DueAt.UTC().Format(time.RFC3339), "notified_at": item.NotifiedAt.UTC().Format(time.RFC3339),
				}
				if err := s.events.Enqueue(wsCtx, "sla.breached", payload); err != nil {
					log.Printf("[sla] ws=%s enqueue ticket=%s stage=%s: %v", wsID, item.TicketID, item.Stage, err)
					if resetErr := s.store.ResetSLANotified(wsCtx, item.TicketID, item.Stage); resetErr != nil {
						log.Printf("[sla] reset notified failed ticket=%s: %v", item.TicketID, resetErr)
					}
				} else {
					observability.IncEvent("sla_breach_notification", item.Stage)
				}
			}
			if len(items) < 50 {
				break
			}
		}
	}
}

func (s *Handler) SLAOverdueCounts(ctx context.Context) (int, int, error) {
	return s.store.SLAOverdueCounts(ctx)
}
