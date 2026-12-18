package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"aster-ai-helpdesk/internal/audit"
	"aster-ai-helpdesk/internal/conversation"
	"aster-ai-helpdesk/internal/platform/database"
)

type summary struct {
	Workspace            string `json:"workspace"`
	DryRun               bool   `json:"dry_run"`
	ConversationDays     int    `json:"conversation_days,omitempty"`
	AuditDays            int    `json:"audit_days,omitempty"`
	ConversationEligible int    `json:"conversation_eligible"`
	ConversationDeleted  int    `json:"conversation_deleted"`
	ConversationHeld     int    `json:"conversation_held"`
	AuditEligible        int    `json:"audit_eligible"`
	AuditDeleted         int    `json:"audit_deleted"`
	AuditHeld            int    `json:"audit_held"`
	HoldAction           string `json:"hold_action,omitempty"`
}

func main() {
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")
	var (
		workspaceSlug    = flag.String("workspace", "", "only process this workspace slug (empty = all)")
		conversationDays = flag.Int("conversation-days", 0, "purge resolved conversations older than N days (0 = off)")
		auditDays        = flag.Int("audit-days", 0, "purge audit logs older than N days (0 = off)")
		batch            = flag.Int("batch", 500, "rows per deletion batch (1-5000)")
		apply            = flag.Bool("apply", false, "execute deletion; default is dry-run")
		holdConversation = flag.String("hold-conversation", "", "conversation UUID to place under legal hold")
		releaseHold      = flag.String("release-hold", "", "conversation UUID to release from legal hold")
		holdReason       = flag.String("hold-reason", "", "required reason when placing a legal hold")
	)
	flag.Parse()
	if *conversationDays < 0 || *auditDays < 0 || *batch < 1 || *batch > 5000 {
		log.Fatal("invalid flags: days must be >=0 and batch 1-5000")
	}
	if *conversationDays == 0 && *auditDays == 0 && *holdConversation == "" && *releaseHold == "" {
		flag.Usage()
		os.Exit(2)
	}
	if (*holdConversation != "" || *releaseHold != "") && *workspaceSlug == "" {
		log.Fatal("-workspace is required with legal-hold flags")
	}
	if *holdConversation != "" && strings.TrimSpace(*holdReason) == "" {
		log.Fatal("-hold-reason is required with -hold-conversation")
	}
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx := context.Background()
	db, err := database.Open(ctx, dbURL)
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	defer db.Close()
	workspaceIDs, err := db.WorkspaceIDs(ctx)
	if err != nil {
		log.Fatalf("list workspaces: %v", err)
	}
	if *workspaceSlug != "" {
		var id string
		if err := db.System(ctx).QueryRow(ctx, `SELECT id::text FROM workspaces WHERE slug = lower($1)`, *workspaceSlug).Scan(&id); err != nil {
			log.Fatalf("workspace %q: %v", *workspaceSlug, err)
		}
		workspaceIDs = []string{id}
	}
	convRepo := conversation.NewRepository(db)
	auditRepo := audit.NewRepository(db)
	out := make([]summary, 0, len(workspaceIDs))
	now := time.Now()
	for _, wsID := range workspaceIDs {
		wctx := database.WithWorkspace(ctx, wsID)
		var slug string
		_ = db.System(ctx).QueryRow(ctx, `SELECT slug FROM workspaces WHERE id = $1::uuid`, wsID).Scan(&slug)
		s := summary{Workspace: slug, DryRun: !*apply, ConversationDays: *conversationDays, AuditDays: *auditDays}
		if *holdConversation != "" || *releaseHold != "" {
			id, held, reason := *holdConversation, true, strings.TrimSpace(*holdReason)
			if *releaseHold != "" {
				id, held, reason = *releaseHold, false, ""
			}
			conv, err := convRepo.SetLegalHold(wctx, id, held, reason)
			if err != nil {
				log.Fatalf("workspace=%s legal hold: %v", slug, err)
			}
			s.HoldAction = fmt.Sprintf("%s legal_hold=%v", conv.ID, conv.LegalHold)
		}
		if *conversationDays > 0 {
			cutoff := now.AddDate(0, 0, -*conversationDays)
			for {
				res, err := convRepo.PurgeResolvedBefore(wctx, cutoff, *batch, !*apply)
				if err != nil {
					log.Fatalf("workspace=%s purge conversations: %v", slug, err)
				}
				s.ConversationEligible = res.Eligible
				s.ConversationHeld = res.Held
				s.ConversationDeleted += res.Deleted
				if !*apply || res.Deleted < *batch {
					break
				}
			}
		}
		if *auditDays > 0 {
			cutoff := now.AddDate(0, 0, -*auditDays)
			for {
				res, err := auditRepo.PurgeBefore(wctx, cutoff, *batch, !*apply)
				if err != nil {
					log.Fatalf("workspace=%s purge audit logs: %v", slug, err)
				}
				s.AuditEligible = res.Eligible
				s.AuditHeld = res.Held
				s.AuditDeleted += res.Deleted
				if !*apply || res.Deleted < *batch {
					break
				}
			}
		}
		if *apply {
			_ = auditRepo.Insert(wctx, audit.Entry{
				ActorName: "retention-cli", Action: "retention.purge", ResourceType: "retention",
				StatusCode: 200, Metadata: map[string]any{
					"conversation_days": *conversationDays, "audit_days": *auditDays,
					"conversations_deleted": s.ConversationDeleted, "audit_deleted": s.AuditDeleted,
					"conversation_held": s.ConversationHeld, "audit_held": s.AuditHeld,
				},
			})
		}
		out = append(out, s)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(out)
}
