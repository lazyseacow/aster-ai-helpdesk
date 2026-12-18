package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// defaultJWTSecret is a known example value kept only so production validation
// can reject it. It is never used as a fallback.
const defaultJWTSecret = "change-me-in-production-please"

// Config holds every runtime setting of the API service. Values are sourced
// exclusively from environment variables so the same binary runs locally and
// in any container platform.
type Config struct {
	AppEnv       string
	Port         string
	Timezone     string
	Location     *time.Location
	CORSOrigins  []string
	CookieSecure bool

	DatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	QdrantURL        string
	QdrantAPIKey     string
	QdrantCollection string

	JWTSecret  string
	JWTTTL     time.Duration
	AdminEmail string
	AdminPass  string
	AdminName  string
	SeedDemo   bool

	// LLM: auto -> openai when an API key is present, otherwise demo.
	LLMProvider    string // auto | openai | demo
	LLMBaseURL     string
	LLMAPIKey      string
	LLMModel       string
	LLMTemperature float64
	LLMTimeout     time.Duration
	LLMMaxTokens   int
	// Optional operator-supplied prices in USD per one million tokens. They are
	// only used to estimate the Prometheus cost counter; default zero means
	// "unpriced", never a guessed provider price.
	LLMInputPricePerMillion  float64
	LLMOutputPricePerMillion float64

	// Embedding: local (built-in hashing embedder) | openai | auto.
	EmbeddingProvider string
	EmbeddingBaseURL  string
	EmbeddingAPIKey   string
	EmbeddingModel    string
	EmbeddingDim      int

	RetrievalTopK              int
	RetrievalMinScore          float64
	HandoffConfidenceThreshold float64
	ContextMessages            int
	// IntentFastPath lets strong, self-contained messages skip the LLM intent
	// call and use the deterministic keyword classifier instead, removing one
	// full model round trip from the reply critical path.
	IntentFastPath bool
	// StreamAnswer streams model answers token-by-token to the conversation's
	// SSE subscribers while still validating the final structured result.
	StreamAnswer bool

	// FAQ vector index consistency: outbox retry cadence and periodic
	// reconciliation interval (0 disables periodic reconciliation).
	FAQSyncInterval      time.Duration
	FAQReconcileInterval time.Duration
	// KnowledgeFetchAllowPrivate enables document/web source fetching to
	// loopback/private targets. False in production to prevent SSRF.
	KnowledgeFetchAllowPrivate bool

	ChatRateLimit  int
	ChatRateWindow time.Duration

	// Webhook delivery worker. Private targets are rejected by default to make
	// SSRF exploitation of a compromised admin account harder.
	WebhookPollInterval            time.Duration
	WebhookAllowPrivateTarget      bool
	ExportPollInterval             time.Duration
	SLAPollInterval                time.Duration
	ChannelReplyAllowPrivate       bool
	ChannelOutboxPollInterval      time.Duration
	ChannelStreamReconcileInterval time.Duration
}

func Load() (*Config, error) {
	// .env is optional; container platforms inject variables directly.
	_ = godotenv.Load()
	_ = godotenv.Load("../.env")

	c := &Config{
		AppEnv:           env("APP_ENV", "development"),
		Port:             env("PORT", "8080"),
		Timezone:         env("APP_TIMEZONE", "Asia/Shanghai"),
		CORSOrigins:      splitCSV(env("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		CookieSecure:     envBool("COOKIE_SECURE", false),
		DatabaseURL:      env("DATABASE_URL", "postgres://aster:aster@localhost:5432/aster?sslmode=disable"),
		RedisAddr:        env("REDIS_ADDR", "localhost:6379"),
		RedisPassword:    env("REDIS_PASSWORD", ""),
		QdrantURL:        strings.TrimRight(env("QDRANT_URL", "http://localhost:6333"), "/"),
		QdrantAPIKey:     env("QDRANT_API_KEY", ""),
		QdrantCollection: env("QDRANT_COLLECTION", "aster_faq"),
		JWTSecret:        env("JWT_SECRET", ""),
		JWTTTL:           envDuration("JWT_TTL_HOURS", 168, time.Hour),
		AdminEmail:       strings.ToLower(env("ADMIN_EMAIL", "")),
		AdminPass:        env("ADMIN_PASSWORD", ""),
		AdminName:        env("ADMIN_NAME", "运营管理员"),
		SeedDemo:         envBool("SEED_DEMO_DATA", false),

		LLMProvider:              strings.ToLower(env("LLM_PROVIDER", "auto")),
		LLMBaseURL:               strings.TrimRight(env("LLM_BASE_URL", "https://api.deepseek.com/v1"), "/"),
		LLMAPIKey:                env("LLM_API_KEY", ""),
		LLMModel:                 env("LLM_MODEL", "deepseek-chat"),
		LLMTemperature:           envFloat("LLM_TEMPERATURE", 0.2),
		LLMTimeout:               envDuration("LLM_TIMEOUT_SECONDS", 45, time.Second),
		LLMMaxTokens:             envInt("LLM_MAX_TOKENS", 900),
		LLMInputPricePerMillion:  envFloat("LLM_INPUT_PRICE_PER_1M_USD", 0),
		LLMOutputPricePerMillion: envFloat("LLM_OUTPUT_PRICE_PER_1M_USD", 0),

		EmbeddingProvider: strings.ToLower(env("EMBEDDING_PROVIDER", "auto")),
		EmbeddingBaseURL:  strings.TrimRight(env("EMBEDDING_BASE_URL", env("LLM_BASE_URL", "https://api.deepseek.com/v1")), "/"),
		EmbeddingAPIKey:   env("EMBEDDING_API_KEY", ""),
		EmbeddingModel:    env("EMBEDDING_MODEL", "text-embedding-3-small"),
		EmbeddingDim:      envInt("EMBEDDING_DIM", 384),

		RetrievalTopK:                  envInt("RETRIEVAL_TOP_K", 4),
		RetrievalMinScore:              envFloat("RETRIEVAL_MIN_SCORE", 0.40),
		HandoffConfidenceThreshold:     envFloat("HANDOFF_CONFIDENCE_THRESHOLD", 0.55),
		ContextMessages:                envInt("CONTEXT_MESSAGES", 12),
		IntentFastPath:                 envBool("INTENT_FAST_PATH", true),
		StreamAnswer:                   envBool("STREAM_ANSWER", true),
		FAQSyncInterval:                envDuration("FAQ_SYNC_INTERVAL_SECONDS", 2, time.Second),
		FAQReconcileInterval:           envDuration("FAQ_RECONCILE_INTERVAL_SECONDS", 300, time.Second),
		KnowledgeFetchAllowPrivate:     envBool("KNOWLEDGE_FETCH_ALLOW_PRIVATE_ADDRESSES", false),
		ChatRateLimit:                  envInt("CHAT_RATE_LIMIT", 30),
		ChatRateWindow:                 envDuration("CHAT_RATE_WINDOW_SECONDS", 60, time.Second),
		WebhookPollInterval:            envDuration("WEBHOOK_POLL_INTERVAL_SECONDS", 3, time.Second),
		WebhookAllowPrivateTarget:      envBool("WEBHOOK_ALLOW_PRIVATE_ADDRESSES", false),
		ExportPollInterval:             envDuration("DATA_EXPORT_POLL_INTERVAL_SECONDS", 2, time.Second),
		SLAPollInterval:                envDuration("SLA_POLL_INTERVAL_SECONDS", 5, time.Second),
		ChannelReplyAllowPrivate:       envBool("CHANNEL_REPLY_ALLOW_PRIVATE_ADDRESSES", false),
		ChannelOutboxPollInterval:      envDuration("CHANNEL_OUTBOX_POLL_INTERVAL_SECONDS", 2, time.Second),
		ChannelStreamReconcileInterval: envDuration("CHANNEL_STREAM_RECONCILE_SECONDS", 15, time.Second),
	}

	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return nil, fmt.Errorf("invalid APP_TIMEZONE %q: %w", c.Timezone, err)
	}
	c.Location = loc

	if c.RedisDB, err = strconv.Atoi(env("REDIS_DB", "0")); err != nil {
		return nil, fmt.Errorf("invalid REDIS_DB: %w", err)
	}

	if c.JWTSecret == "" {
		return nil, fmt.Errorf("JWT_SECRET must not be empty")
	}
	if c.AppEnv == "production" {
		switch c.JWTSecret {
		case defaultJWTSecret,
			"local-dev-jwt-secret-please-change-in-production-2026",
			"replace-with-openssl-rand-hex-32":
			return nil, fmt.Errorf("JWT_SECRET must be a strong random value in production (refusing known default/placeholder)")
		}
		if len(c.JWTSecret) < 16 {
			return nil, fmt.Errorf("JWT_SECRET must be at least 16 characters in production")
		}
	}
	if c.AdminEmail == "" {
		return nil, fmt.Errorf("ADMIN_EMAIL must be set")
	}
	if c.AdminPass == "" {
		return nil, fmt.Errorf("ADMIN_PASSWORD must be set")
	}
	if c.AppEnv == "production" {
		switch c.AdminPass {
		case "Admin@12345", "replace-with-a-strong-admin-password":
			return nil, fmt.Errorf("ADMIN_PASSWORD must be a strong random value in production (refusing known default/placeholder)")
		}
		if len(c.AdminPass) < 8 {
			return nil, fmt.Errorf("ADMIN_PASSWORD must be at least 8 characters in production")
		}
		if c.AdminEmail == "admin@example.com" || c.AdminEmail == "admin@aster.local" {
			return nil, fmt.Errorf("ADMIN_EMAIL must be changed from the example value in production")
		}
	}
	if c.EmbeddingDim < 32 || c.EmbeddingDim > 8192 {
		return nil, fmt.Errorf("EMBEDDING_DIM must be between 32 and 8192")
	}

	// Resolve auto providers once so the rest of the app can branch on concrete modes.
	switch c.LLMProvider {
	case "auto":
		if c.LLMAPIKey != "" {
			c.LLMProvider = "openai"
		} else {
			c.LLMProvider = "demo"
		}
	case "openai":
		if c.LLMAPIKey == "" || c.LLMBaseURL == "" || c.LLMModel == "" {
			return nil, fmt.Errorf("LLM_PROVIDER=openai requires LLM_BASE_URL, LLM_API_KEY and LLM_MODEL")
		}
	case "demo":
	default:
		return nil, fmt.Errorf("unsupported LLM_PROVIDER %q", c.LLMProvider)
	}

	switch c.EmbeddingProvider {
	case "auto":
		if c.EmbeddingAPIKey != "" {
			c.EmbeddingProvider = "openai"
		} else {
			c.EmbeddingProvider = "local"
		}
	case "openai":
		if c.EmbeddingAPIKey == "" || c.EmbeddingBaseURL == "" || c.EmbeddingModel == "" {
			return nil, fmt.Errorf("EMBEDDING_PROVIDER=openai requires EMBEDDING_BASE_URL, EMBEDDING_API_KEY and EMBEDDING_MODEL")
		}
		if c.EmbeddingDim == 384 {
			log.Printf("[config] WARNING: EMBEDDING_PROVIDER=openai with default EMBEDDING_DIM=384; set EMBEDDING_DIM to match %s", c.EmbeddingModel)
		}
	case "local":
	default:
		return nil, fmt.Errorf("unsupported EMBEDDING_PROVIDER %q", c.EmbeddingProvider)
	}

	if c.ChatRateLimit <= 0 {
		c.ChatRateLimit = 30
	}
	if c.ContextMessages <= 0 {
		c.ContextMessages = 12
	}
	if c.RetrievalTopK <= 0 {
		c.RetrievalTopK = 4
	}

	return c, nil
}

func env(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		log.Printf("[config] invalid %s=%q, using default %d", key, v, fallback)
		return fallback
	}
	return n
}

func envFloat(key string, fallback float64) float64 {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		log.Printf("[config] invalid %s=%q, using default %v", key, v, fallback)
		return fallback
	}
	return f
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		log.Printf("[config] invalid %s=%q, using default %v", key, v, fallback)
		return fallback
	}
	return b
}

func envDuration(key string, fallback float64, unit time.Duration) time.Duration {
	return time.Duration(envFloat(key, fallback) * float64(unit))
}

func splitCSV(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
