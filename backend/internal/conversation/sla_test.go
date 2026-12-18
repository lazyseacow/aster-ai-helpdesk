package conversation

import (
	"testing"
	"time"
)

func TestApplyTicketSLA(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	due := now.Add(-time.Minute)
	before := due.Add(-time.Minute)
	after := due.Add(time.Minute)

	waiting := HandoffTicket{FirstResponseDueAt: &due, ResolutionDueAt: &due}
	applyTicketSLA(&waiting, now)
	if !waiting.FirstResponseBreached || !waiting.ResolutionBreached {
		t.Fatalf("overdue waiting ticket should be breached: %+v", waiting)
	}
	answered := HandoffTicket{FirstResponseDueAt: &due, FirstResponseAt: &before, ResolutionDueAt: &due, ResolvedAt: &after}
	applyTicketSLA(&answered, now)
	if answered.FirstResponseBreached || !answered.ResolutionBreached {
		t.Fatalf("answered on time but resolved late should breach only resolution: %+v", answered)
	}
	onTime := HandoffTicket{FirstResponseDueAt: &due, FirstResponseAt: &before, ResolutionDueAt: &due, ResolvedAt: &before}
	applyTicketSLA(&onTime, now)
	if onTime.FirstResponseBreached || onTime.ResolutionBreached {
		t.Fatalf("both met SLA should not breach: %+v", onTime)
	}
}
