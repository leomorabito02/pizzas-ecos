package config

import (
	"strings"
	"testing"
)

func validEnvMap() map[string]string {
	return map[string]string{
		"DATABASE_URL":         "postgres://user:pass@localhost:5432/db?sslmode=disable",
		"JWT_SECRET":           "super-secure-jwt-secret-key-at-least-32-chars",
		"ENCRYPTION_KEY":       strings.Repeat("a", 64),
		"HMAC_KEY":             strings.Repeat("b", 64),
		"CORS_ALLOWED_ORIGINS": "https://ecos-ventas-pizzas.netlify.app, http://localhost:5000",
		"TRUSTED_PROXIES":      "10.0.0.0/8, 127.0.0.1",
		"GO_ENV":               "production",
		"PORT":                 "9090",
	}
}

func TestLoadFromEnv_ValidProduction(t *testing.T) {
	// Arrange
	env := validEnvMap()

	// Act
	cfg, err := LoadFromEnv(func(k string) string { return env[k] })

	// Assert
	if err != nil {
		t.Fatalf("LoadFromEnv() unexpected error: %v", err)
	}
	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want 9090", cfg.Port)
	}
	if len(cfg.CORSAllowedOrigins) != 2 {
		t.Errorf("CORSAllowedOrigins len = %d, want 2", len(cfg.CORSAllowedOrigins))
	}
	if len(cfg.TrustedProxies) != 2 {
		t.Errorf("TrustedProxies len = %d, want 2", len(cfg.TrustedProxies))
	}
}

func TestLoadFromEnv_RejectsMissingOrWeakSecrets(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]string)
	}{
		{"missing DATABASE_URL", func(m map[string]string) { delete(m, "DATABASE_URL") }},
		{"missing JWT_SECRET", func(m map[string]string) { delete(m, "JWT_SECRET") }},
		{"short JWT_SECRET", func(m map[string]string) { m["JWT_SECRET"] = "short" }},
		{"legacy default JWT_SECRET in prod", func(m map[string]string) { m["JWT_SECRET"] = weakLegacySecret }},
		{"invalid ENCRYPTION_KEY length", func(m map[string]string) { m["ENCRYPTION_KEY"] = "abcd" }},
		{"invalid HMAC_KEY hex", func(m map[string]string) { m["HMAC_KEY"] = strings.Repeat("z", 64) }},
		{"missing CORS in prod", func(m map[string]string) { delete(m, "CORS_ALLOWED_ORIGINS") }},
		{"invalid TRUSTED_PROXIES", func(m map[string]string) { m["TRUSTED_PROXIES"] = "not-an-ip" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Arrange
			env := validEnvMap()
			tc.mutate(env)

			// Act
			_, err := LoadFromEnv(func(k string) string { return env[k] })

			// Assert
			if err == nil {
				t.Fatalf("LoadFromEnv() expected error for %s, got nil", tc.name)
			}
		})
	}
}

func TestLoadFromEnv_DefaultsInDevelopment(t *testing.T) {
	// Arrange
	env := validEnvMap()
	delete(env, "GO_ENV")
	delete(env, "PORT")
	delete(env, "CORS_ALLOWED_ORIGINS")
	env["ENV"] = ""

	// Act
	cfg, err := LoadFromEnv(func(k string) string { return env[k] })

	// Assert
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Env != "development" || cfg.Port != defaultPort || len(cfg.CORSAllowedOrigins) == 0 {
		t.Errorf("unexpected defaults: env=%q port=%q origins=%d", cfg.Env, cfg.Port, len(cfg.CORSAllowedOrigins))
	}
}

func TestEnsurePgBouncerCompatibleDSN(t *testing.T) {
	// Arrange & Act
	already := ensurePgBouncerCompatibleDSN("postgres://u:p@h/db?binary_parameters=yes")
	urlAdded := ensurePgBouncerCompatibleDSN("postgres://u:p@h/db?sslmode=require")
	kvAdded := ensurePgBouncerCompatibleDSN("host=localhost dbname=test")

	// Assert
	if already != "postgres://u:p@h/db?binary_parameters=yes" {
		t.Errorf("already = %q", already)
	}
	if !strings.Contains(urlAdded, "binary_parameters=yes") || !strings.Contains(urlAdded, "sslmode=require") {
		t.Errorf("urlAdded = %q", urlAdded)
	}
	if !strings.HasSuffix(kvAdded, "binary_parameters=yes") {
		t.Errorf("kvAdded = %q", kvAdded)
	}
}
