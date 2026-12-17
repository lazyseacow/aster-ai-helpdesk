package config

import (
	"strings"
	"testing"
)

func TestLoadRejectsDefaultJWTSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", defaultJWTSecret)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected production default JWT secret to be rejected, got %v", err)
	}
}

func TestLoadRejectsComposeDefaultJWTSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "local-dev-jwt-secret-please-change-in-production-2026")
	if _, err := Load(); err == nil {
		t.Fatalf("expected compose default JWT secret to be rejected in production")
	}
}

func TestLoadRejectsPlaceholderJWTSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "replace-with-openssl-rand-hex-32")
	if _, err := Load(); err == nil {
		t.Fatalf("expected placeholder JWT secret to be rejected in production")
	}
}

func TestLoadAcceptsStrongJWTSecretInProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "f3c1a9b7e2d84f60a1b2c3d4e5f60718")
	if _, err := Load(); err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
}

func TestLoadAllowsDefaultJWTSecretInDevelopment(t *testing.T) {
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", defaultJWTSecret)
	if _, err := Load(); err != nil {
		t.Fatalf("development should allow the default secret: %v", err)
	}
}
