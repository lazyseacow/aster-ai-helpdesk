package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"aster-ai-helpdesk/internal/analytics"
	"aster-ai-helpdesk/internal/apikey"
	"aster-ai-helpdesk/internal/app"
	"aster-ai-helpdesk/internal/audit"
	"aster-ai-helpdesk/internal/conversation"
	"aster-ai-helpdesk/internal/demo"
	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/knowledge"
	"aster-ai-helpdesk/internal/platform/ai"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/config"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/realtime"
	"aster-ai-helpdesk/internal/platform/vector"
	"aster-ai-helpdesk/internal/profile"
	"aster-ai-helpdesk/internal/webhook"
	"aster-ai-helpdesk/internal/widget"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[aster] ")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()

	db, err := database.OpenWithRetry(ctx, cfg.DatabaseURL, 30, 2*time.Second)
	if err != nil {
		log.Fatalf("connect postgres: %v", err)
	}
	defer db.Close()

	if err := db.Migrate(ctx); err != nil {
		log.Fatalf("migrate database: %v", err)
	}
	profileSvc := profile.NewService(profile.NewRepository(db))
	if err := profileSvc.EnsureDefaults(ctx); err != nil {
		log.Fatalf("ensure service profile: %v", err)
	}

	idRepo := identity.NewRepository(db)
	faqRepo := knowledge.NewRepository(db)
	admin, err := idRepo.SeedAdmin(ctx, cfg.AdminName, cfg.AdminEmail, cfg.AdminPass)
	if err != nil {
		log.Fatalf("seed admin: %v", err)
	}
	if cfg.AdminPass == "Admin@12345" {
		log.Printf("WARNING: default admin password is in use for %s — change ADMIN_PASSWORD before going to production", cfg.AdminEmail)
	}
	if err := faqRepo.SeedFAQs(ctx); err != nil {
		log.Fatalf("seed faqs: %v", err)
	}

	rdb := cache.New(cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	defer rdb.Close()
	pingCtx, pingCancel := context.WithTimeout(ctx, 2*time.Second)
	if err := rdb.Ping(pingCtx); err != nil {
		log.Printf("WARNING: redis unavailable at %s (%v); cache/rate-limit will fail open", cfg.RedisAddr, err)
	} else {
		log.Printf("redis connected: %s", cfg.RedisAddr)
	}
	pingCancel()

	var embedder ai.Embedder
	switch cfg.EmbeddingProvider {
	case "openai":
		embedder = ai.NewOpenAIEmbedder(cfg.EmbeddingBaseURL, cfg.EmbeddingAPIKey, cfg.EmbeddingModel, cfg.EmbeddingDim)
	default:
		embedder = ai.NewLocalEmbedder(cfg.EmbeddingDim)
	}
	log.Printf("embedding provider: %s (dim=%d)", embedder.Name(), embedder.Dim())

	var llm ai.LLM
	switch cfg.LLMProvider {
	case "openai":
		llm = ai.NewOpenAIClient(cfg.LLMBaseURL, cfg.LLMAPIKey, cfg.LLMModel, cfg.LLMTemperature, cfg.LLMMaxTokens, cfg.LLMTimeout)
	default:
		llm = ai.NewDemoEngine()
	}
	log.Printf("llm provider: %s", llm.Name())
	if llm.Name() == "demo" {
		log.Printf("NOTE: LLM_API_KEY is empty — running with the deterministic demo engine. Set LLM_PROVIDER=openai and LLM_API_KEY for real model answers.")
	}

	qdrant := vector.New(cfg.QdrantURL, cfg.QdrantAPIKey, cfg.QdrantCollection)
	var recreated bool
	if err := retry(ctx, 15, 2*time.Second, func() error {
		var e error
		recreated, e = qdrant.EnsureCollection(ctx, embedder.Dim())
		return e
	}); err != nil {
		log.Fatalf("init qdrant: %v", err)
	}
	log.Printf("qdrant ready: %s / collection=%s (recreated=%v)", cfg.QdrantURL, cfg.QdrantCollection, recreated)

	ret := knowledge.NewRetriever(faqRepo, qdrant, embedder, rdb, cfg.RetrievalTopK, cfg.RetrievalMinScore)

	// FAQ vector index bootstrap: a missing/changed embedding fingerprint or an
	// empty collection triggers a full rebuild; otherwise reconcile the index
	// against PostgreSQL (source of truth) and drain pending outbox tasks.
	ret.BootstrapFAQIndex(ctx, recreated)
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	ret.StartFAQWorker(workerCtx, cfg.FAQSyncInterval, cfg.FAQReconcileInterval)

	// With Redis available the hub bridges through Pub/Sub so events reach SSE
	// subscribers connected to any API replica; without it the hub stays
	// in-process and the app keeps working on a single replica.
	var hub *realtime.Hub
	if rdb != nil && rdb.Client() != nil {
		hub = realtime.NewRedisHub(rdb.Client(), realtime.DefaultChannel)
	} else {
		hub = realtime.NewHub()
	}
	defer hub.Close()

	faqSvc := knowledge.NewService(faqRepo, ret, qdrant, cfg.KnowledgeFetchAllowPrivate)
	faqHandler := knowledge.NewHandler(faqSvc)
	webhookSvc := webhook.NewService(webhook.NewRepository(db), cfg.WebhookAllowPrivateTarget, cfg.WebhookPollInterval)
	convRepo := conversation.NewRepository(db)
	convSvc := conversation.New(cfg, convRepo, rdb, ret, llm, embedder, hub)
	convSvc.SetProfileProvider(profileSvc)
	convHandler := conversation.NewHandler(convSvc, hub, idRepo, webhookSvc)
	convHandler.ConfigureChannelReplies(cfg.ChannelReplyAllowPrivate)
	convHandler.StartExportWorker(workerCtx, cfg.ExportPollInterval)
	convHandler.StartSLAWorker(workerCtx, cfg.SLAPollInterval)
	convHandler.StartChannelOutboxWorker(workerCtx, cfg.ChannelOutboxPollInterval)
	convHandler.StartChannelStreamWorkers(workerCtx, cfg.ChannelStreamReconcileInterval)
	faqHandler.SetEventPublisher(webhookSvc)
	idHandler := identity.NewHandler(cfg, idRepo, rdb)
	analyticsHandler := analytics.NewHandler(analytics.NewRepository(db, convRepo), cfg.Location)
	auditRepo := audit.NewRepository(db)
	auditRecorder := audit.NewRecorder(auditRepo)
	auditHandler := audit.NewHandler(auditRepo)
	idHandler.SetAudit(auditRecorder)
	apiKeyHandler := apikey.NewHandler(apikey.NewService(apikey.NewRepository(db)))
	webhookSvc.Start(workerCtx)
	webhookHandler := webhook.NewHandler(webhookSvc)
	widgetHandler := widget.NewHandler(widget.NewService(widget.NewRepository(db), idHandler, rdb))
	profileHandler := profile.NewHandler(profileSvc)

	if cfg.SeedDemo {
		n, err := demo.SeedDemoData(ctx, db, admin.ID, cfg.Location)
		if err != nil {
			log.Printf("WARNING: seed demo data failed: %v", err)
		} else if n > 0 {
			log.Printf("demo dataset seeded: %d conversations", n)
		}
	}

	srv := app.New(cfg, db, rdb, hub, idHandler, convHandler, faqSvc, faqHandler, analyticsHandler,
		auditHandler, apiKeyHandler, widgetHandler, webhookHandler, profileHandler)
	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      90 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("API listening on :%s (env=%s, timezone=%s)", cfg.Port, cfg.AppEnv, cfg.Timezone)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}

func retry(ctx context.Context, attempts int, delay time.Duration, fn func() error) error {
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := fn(); err == nil {
			return nil
		} else {
			lastErr = err
			log.Printf("retrying (%d/%d): %v", i+1, attempts, err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
	}
	return lastErr
}
