package config

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

// Config holds validated runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	Env                string
	DatabaseURL        string
	JWTSecret          []byte
	EncryptionKey      []byte
	HMACKey            []byte
	CORSAllowedOrigins []string
	TrustedProxies     []netip.Prefix
	DBMaxOpenConns     int
	DBMaxIdleConns     int
	DBConnMaxLifetime  time.Duration
	DBConnMaxIdleTime  time.Duration
	QueryTimeout       time.Duration
}

const (
	minJWTSecretLen    = 16
	weakLegacySecret   = "uytrewghbvcxbvnbvnz"
	defaultPort        = "8080"
	defaultMaxOpen     = 25
	defaultMaxIdle     = 5
	defaultMaxLifetime = 3 * time.Minute
	defaultMaxIdleTime = 30 * time.Second
	defaultQueryTO     = 10 * time.Second
)

var defaultDevOrigins = []string{
	"http://localhost:5000",
	"http://127.0.0.1:5000",
	"http://localhost:3000",
	"https://ecos-ventas-pizzas.netlify.app",
	"https://qa-ecos-ventas-pizzas.netlify.app",
}

// Load reads .env (if present) and validates all required environment variables fail-fast.
func Load() (*Config, error) {
	_ = godotenv.Load()
	return LoadFromEnv(os.Getenv)
}

// LoadFromEnv loads and validates configuration using the provided environment lookup function.
func LoadFromEnv(getenv func(string) string) (*Config, error) {
	env := strings.ToLower(strings.TrimSpace(getenv("GO_ENV")))
	if env == "" {
		env = strings.ToLower(strings.TrimSpace(getenv("ENV")))
	}
	if env == "" {
		env = "development"
	}

	port := strings.TrimSpace(getenv("PORT"))
	if port == "" {
		port = defaultPort
	}

	dbURL := strings.TrimSpace(getenv("DATABASE_URL"))
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	jwtSecret := strings.TrimSpace(getenv("JWT_SECRET"))
	if len(jwtSecret) < minJWTSecretLen {
		return nil, fmt.Errorf("JWT_SECRET is required and must be at least %d characters", minJWTSecretLen)
	}
	if env == "production" && jwtSecret == weakLegacySecret {
		return nil, fmt.Errorf("JWT_SECRET cannot use legacy default secret in production")
	}

	encKey, err := decodeHexKey("ENCRYPTION_KEY", getenv("ENCRYPTION_KEY"))
	if err != nil {
		return nil, err
	}

	hmacKey, err := decodeHexKey("HMAC_KEY", getenv("HMAC_KEY"))
	if err != nil {
		return nil, err
	}

	origins := parseCSV(getenv("CORS_ALLOWED_ORIGINS"))
	if len(origins) == 0 {
		if env == "production" {
			return nil, fmt.Errorf("CORS_ALLOWED_ORIGINS is required in production")
		}
		origins = append([]string(nil), defaultDevOrigins...)
	}

	trustedProxies, err := parseTrustedProxies(getenv("TRUSTED_PROXIES"))
	if err != nil {
		return nil, err
	}

	return &Config{
		Port:               port,
		Env:                env,
		DatabaseURL:        dbURL,
		JWTSecret:          []byte(jwtSecret),
		EncryptionKey:      encKey,
		HMACKey:            hmacKey,
		CORSAllowedOrigins: origins,
		TrustedProxies:     trustedProxies,
		DBMaxOpenConns:     defaultMaxOpen,
		DBMaxIdleConns:     defaultMaxIdle,
		DBConnMaxLifetime:  defaultMaxLifetime,
		DBConnMaxIdleTime:  defaultMaxIdleTime,
		QueryTimeout:       defaultQueryTO,
	}, nil
}

// ensurePgBouncerCompatibleDSN appends binary_parameters=yes for lib/pq when not already set,
// preventing "pq: unnamed prepared statement does not exist" on Neon/PgBouncer transaction poolers.
func ensurePgBouncerCompatibleDSN(raw string) string {
	if strings.Contains(raw, "binary_parameters=") {
		return raw
	}
	if strings.HasPrefix(raw, "postgres://") || strings.HasPrefix(raw, "postgresql://") {
		parsed, err := url.Parse(raw)
		if err == nil {
			q := parsed.Query()
			q.Set("binary_parameters", "yes")
			parsed.RawQuery = q.Encode()
			return parsed.String()
		}
	}
	return strings.TrimSpace(raw) + " binary_parameters=yes"
}

// InitDB opens a PostgreSQL connection pool configured with timeouts and verifies connectivity.
func InitDB(ctx context.Context, cfg *Config) (*sql.DB, error) {
	db, err := sql.Open("postgres", ensurePgBouncerCompatibleDSN(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("opening database connection: %w", err)
	}

	db.SetMaxOpenConns(cfg.DBMaxOpenConns)
	db.SetMaxIdleConns(cfg.DBMaxIdleConns)
	db.SetConnMaxLifetime(cfg.DBConnMaxLifetime)
	db.SetConnMaxIdleTime(cfg.DBConnMaxIdleTime)

	pingCtx, cancel := context.WithTimeout(ctx, cfg.QueryTimeout)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("pinging database: %w", err)
	}

	return db, nil
}

func decodeHexKey(name, raw string) ([]byte, error) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 64 {
		return nil, fmt.Errorf("%s must be a 32-byte hex string (64 chars), got %d", name, len(trimmed))
	}
	decoded, err := hex.DecodeString(trimmed)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid hex: %w", name, err)
	}
	return decoded, nil
}

func parseCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	entries := parseCSV(raw)
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, entry := range entries {
		if strings.Contains(entry, "/") {
			p, err := netip.ParsePrefix(entry)
			if err != nil {
				return nil, fmt.Errorf("invalid TRUSTED_PROXIES CIDR %q: %w", entry, err)
			}
			prefixes = append(prefixes, p)
			continue
		}
		addr, err := netip.ParseAddr(entry)
		if err != nil {
			return nil, fmt.Errorf("invalid TRUSTED_PROXIES IP %q: %w", entry, err)
		}
		bits := 32
		if addr.Is6() {
			bits = 128
		}
		prefixes = append(prefixes, netip.PrefixFrom(addr, bits))
	}
	return prefixes, nil
}
