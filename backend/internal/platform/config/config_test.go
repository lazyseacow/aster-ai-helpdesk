package config

import (
	"strings"
	"testing"
)

const strongTestJWTSecret = "f3c1a9b7e2d84f60a1b2c3d4e5f60718"

func setRequiredAdminEnv(t *testing.T) {
	t.Helper()
	t.Setenv("ADMIN_EMAIL", "admin@example.org")
	t.Setenv("ADMIN_PASSWORD", "StrongPass123!")
}

func TestLoadRejectsDefaultJWTSecretInProduction(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", defaultJWTSecret)
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected production default JWT secret to be rejected, got %v", err)
	}
}

func TestLoadRejectsComposeDefaultJWTSecretInProduction(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "local-dev-jwt-secret-please-change-in-production-2026")
	if _, err := Load(); err == nil {
		t.Fatalf("expected compose default JWT secret to be rejected in production")
	}
}

func TestLoadRejectsPlaceholderJWTSecretInProduction(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", "replace-with-openssl-rand-hex-32")
	if _, err := Load(); err == nil {
		t.Fatalf("expected placeholder JWT secret to be rejected in production")
	}
}

func TestLoadAcceptsStrongJWTSecretInProduction(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("JWT_SECRET", strongTestJWTSecret)
	if _, err := Load(); err != nil {
		t.Fatalf("expected valid production config, got %v", err)
	}
}

func TestLoadAllowsDefaultJWTSecretInDevelopment(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", defaultJWTSecret)
	if _, err := Load(); err != nil {
		t.Fatalf("development should allow an explicitly configured default secret: %v", err)
	}
}

func TestLoadRequiresJWTSecret(t *testing.T) {
	setRequiredAdminEnv(t)
	t.Setenv("APP_ENV", "development")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Fatalf("expected missing JWT_SECRET to be rejected, got %v", err)
	}
}

func TestLoadRequiresAdminCredentials(t *testing.T) {
	t.Run("email", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", strongTestJWTSecret)
		t.Setenv("ADMIN_EMAIL", "")
		t.Setenv("ADMIN_PASSWORD", "StrongPass123!")
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ADMIN_EMAIL") {
			t.Fatalf("expected missing ADMIN_EMAIL to be rejected, got %v", err)
		}
	})
	t.Run("password", func(t *testing.T) {
		t.Setenv("APP_ENV", "production")
		t.Setenv("JWT_SECRET", strongTestJWTSecret)
		t.Setenv("ADMIN_EMAIL", "admin@example.org")
		t.Setenv("ADMIN_PASSWORD", "")
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ADMIN_PASSWORD") {
			t.Fatalf("expected missing ADMIN_PASSWORD to be rejected, got %v", err)
		}
	})
}

func TestLoadRejectsWeakAdminPasswordInProduction(t *testing.T) {
	for _, password := range []string{"Admin@12345", "replace-with-a-strong-admin-password", "short1"} {
		t.Run(password, func(t *testing.T) {
			setRequiredAdminEnv(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("JWT_SECRET", strongTestJWTSecret)
			t.Setenv("ADMIN_PASSWORD", password)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ADMIN_PASSWORD") {
				t.Fatalf("expected weak production admin password %q to be rejected, got %v", password, err)
			}
		})
	}
}

func TestLoadRejectsExampleAdminEmailInProduction(t *testing.T) {
	for _, email := range []string{"admin@example.com", "admin@aster.local"} {
		t.Run(email, func(t *testing.T) {
			setRequiredAdminEnv(t)
			t.Setenv("APP_ENV", "production")
			t.Setenv("JWT_SECRET", strongTestJWTSecret)
			t.Setenv("ADMIN_EMAIL", email)
			if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ADMIN_EMAIL") {
				t.Fatalf("expected example admin email %q to be rejected in production, got %v", email, err)
			}
		})
	}
}
