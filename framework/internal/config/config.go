package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

// Environment names the deployment target (required env APP_ENV).
type Environment string

const (
	EnvDev  Environment = "dev"
	EnvTest Environment = "test"
	EnvProd Environment = "prod"
)

func parseEnvironment(raw string) (Environment, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "dev":
		return EnvDev, nil
	case "test":
		return EnvTest, nil
	case "prod", "production":
		return EnvProd, nil
	case "":
		return "", fmt.Errorf("empty APP_ENV")
	default:
		return "", fmt.Errorf("must be dev, test, or prod (got %q)", raw)
	}
}

type Config struct {
	AppName      string
	Env          Environment
	Port         string
	HTTP         HTTPConfig
	PG           PGConfig
	Redis        RedisConfig
	Kafka        KafkaConfig
	RateLimit    RateLimitConfig
	Registration RegistrationConfig
	JWT          JWTConfig
	BcryptCost   int
	I18n         I18nConfig
}

// MailLogOnly is true in dev: outbound email should be logged only, not sent (see internal/email).
func (c Config) MailLogOnly() bool {
	return c.Env == EnvDev
}

// loadDotenvStack loads, in order (later wins on duplicate keys):
// 1) `.env` in cwd, 2) `framework/.env`, 3) `framework/.{dev|test|prod}.env`, 4) `.{dev|test|prod}.env` in cwd.
//
// Step 3–4 run only when APP_ENV is already set after step 1–2 (e.g. APP_ENV in `framework/.env`, or exported in the shell).
// Use `.prod.env` for production (APP_ENV prod or production), not `.proc.env`.
func loadDotenvStack() {
	_ = godotenv.Load(".env")
	_ = godotenv.Load("framework/.env")

	raw := strings.TrimSpace(os.Getenv("APP_ENV"))
	env, err := parseEnvironment(raw)
	if err != nil {
		return
	}
	// File names: .dev.env, .test.env, .prod.env (APP_ENV production → prod).
	rel := "." + string(env) + ".env"
	_ = godotenv.Load(filepath.Join("framework", rel))
	_ = godotenv.Load(rel)
}

// Load reads dotenv files (see loadDotenvStack), then builds Config from **required**
// environment variables only (no in-code defaults). Missing or invalid values produce a joined error.
func Load() (Config, error) {
	loadDotenvStack()

	var l loader
	appEnvRaw := l.str("APP_ENV")
	env, err := parseEnvironment(appEnvRaw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("env APP_ENV: %w", err))
	}
	trustedProxies, trustedErr := parseTrustedProxyCIDRs()
	if trustedErr != nil {
		l.errs = append(l.errs, trustedErr)
	}

	cfg := Config{
		AppName: l.str("APP_NAME"),
		Env:     env,
		Port:    l.str("APP_PORT"),
		HTTP: HTTPConfig{
			ReadHeaderTimeout:   l.duration("HTTP_READ_HEADER_TIMEOUT"),
			ReadTimeout:         l.duration("HTTP_READ_TIMEOUT"),
			WriteTimeout:        l.duration("HTTP_WRITE_TIMEOUT"),
			IdleTimeout:         l.duration("HTTP_IDLE_TIMEOUT"),
			TrustedProxyCIDRs:   trustedProxies,
		},
		PG: PGConfig{
			Host:                 l.str("PG_HOST"),
			Port:                 l.int("PG_PORT"),
			User:                 l.str("PG_USER"),
			Password:             l.str("PG_PASSWORD"),
			DBName:               l.str("PG_DB"),
			SSLMode:              l.str("PG_SSL_MODE"),
			MaxOpenConnsPerCore:  l.intMin("PG_MAX_OPEN_CONNS_PER_CORE", 1),
			MaxIdleConnsPerCore:  l.intMin("PG_MAX_IDLE_CONNS_PER_CORE", 1),
			ConnMaxLifetimeSec:   l.intMin("PG_CONN_MAX_LIFETIME_SEC", 1),
			ConnMaxIdleTimeSec:   l.intMin("PG_CONN_MAX_IDLE_TIME_SEC", 1),
			MinTotalMaxOpenConns: l.intMin("PG_MIN_TOTAL_MAX_OPEN_CONNS", 1),
			MinTotalMaxIdleConns: l.intMin("PG_MIN_TOTAL_MAX_IDLE_CONNS", 1),
		},
		Redis: RedisConfig{
			Addr:                 l.str("REDIS_ADDR"),
			Password:             l.str("REDIS_PASSWORD"),
			DB:                   l.intMin("REDIS_DB", 0),
			PoolSizePerCore:      l.intMin("REDIS_POOL_SIZE_PER_CORE", 1),
			MinIdleConnsPerCore:  l.intMin("REDIS_MIN_IDLE_CONNS_PER_CORE", 1),
			MinTotalPoolSize:     l.intMin("REDIS_MIN_TOTAL_POOL_SIZE", 1),
			MinTotalMinIdleConns: l.intMin("REDIS_MIN_TOTAL_MIN_IDLE_CONNS", 1),
			ConnMaxIdleTimeSec:   l.intMin("REDIS_CONN_MAX_IDLE_TIME_SEC", 0),
			ConnMaxLifetimeSec:   l.intMin("REDIS_CONN_MAX_LIFETIME_SEC", 0),
		},
		Kafka: KafkaConfig{
			Brokers: l.csv("KAFKA_BROKERS"),
		},
		RateLimit: RateLimitConfig{
			RegisterPerIPWindowSec:       l.intMin("RL_REGISTER_PER_IP_WINDOW_SEC", 1),
			RegisterPerIPMax:             l.intMin("RL_REGISTER_PER_IP_MAX", 1),
			RegisterPerEmailWindowSec:    l.intMin("RL_REGISTER_PER_EMAIL_WINDOW_SEC", 1),
			RegisterPerEmailMax:          l.intMin("RL_REGISTER_PER_EMAIL_MAX", 1),
			VerifyPerIPWindowSec:         l.intMin("RL_VERIFY_PER_IP_WINDOW_SEC", 1),
			VerifyPerIPMax:               l.intMin("RL_VERIFY_PER_IP_MAX", 1),
			VerifyPerEmailWindowSec:      l.intMin("RL_VERIFY_PER_EMAIL_WINDOW_SEC", 1),
			VerifyPerEmailMax:            l.intMin("RL_VERIFY_PER_EMAIL_MAX", 1),
			ResendCooldownSec:            l.intMin("RL_RESEND_VERIFICATION_COOLDOWN_SEC", 1),
			ResendMaxPerEmailPerDay:      l.intMin("RL_RESEND_VERIFICATION_MAX_PER_EMAIL_PER_DAY", 1),
			ResendPerIPWindowSec:         l.intMin("RL_RESEND_PER_IP_WINDOW_SEC", 1),
			ResendPerIPMax:               l.intMin("RL_RESEND_PER_IP_MAX", 1),
			RegisterTicketPerIPWindowSec: l.intMin("RL_REGISTER_TICKET_PER_IP_WINDOW_SEC", 1),
			RegisterTicketPerIPMax:       l.intMin("RL_REGISTER_TICKET_PER_IP_MAX", 1),
			AuthLoginPerIPWindowSec:      l.intMin("RL_AUTH_LOGIN_PER_IP_WINDOW_SEC", 1),
			AuthLoginPerIPMax:            l.intMin("RL_AUTH_LOGIN_PER_IP_MAX", 1),
			AuthLoginPerEmailWindowSec:   l.intMin("RL_AUTH_LOGIN_PER_EMAIL_WINDOW_SEC", 1),
			AuthLoginPerEmailMax:         l.intMin("RL_AUTH_LOGIN_PER_EMAIL_MAX", 1),
			AuthRefreshPerIPWindowSec:    l.intMin("RL_AUTH_REFRESH_PER_IP_WINDOW_SEC", 1),
			AuthRefreshPerIPMax:          l.intMin("RL_AUTH_REFRESH_PER_IP_MAX", 1),
			AuthRefreshPerSubWindowSec:   l.intMin("RL_AUTH_REFRESH_PER_SUB_WINDOW_SEC", 1),
			AuthRefreshPerSubMax:         l.intMin("RL_AUTH_REFRESH_PER_SUB_MAX", 1),
			AuthLogoutPerIPWindowSec:     l.intMin("RL_AUTH_LOGOUT_PER_IP_WINDOW_SEC", 1),
			AuthLogoutPerIPMax:           l.intMin("RL_AUTH_LOGOUT_PER_IP_MAX", 1),
		},
		Registration: RegistrationConfig{
			PendingVerificationTTLSec: l.intRange("REGISTRATION_PENDING_VERIFICATION_TTL_SEC", 30, 7*24*3600),
			PendingRedisKeyPrefix:     normalizeRedisKeyPrefix(l.str("REGISTRATION_PENDING_REDIS_KEY_PREFIX")),
			OTPPepper:                 l.str("REGISTRATION_OTP_PEPPER"),
		},
		JWT: JWTConfig{
			Secret:        l.str("JWT_SECRET"),
			AccessTTLSec:  l.intMin("JWT_ACCESS_TTL_SEC", 1),
			RefreshTTLSec: l.intMin("JWT_REFRESH_TTL_SEC", 1),
		},
		BcryptCost: l.intRange("BCRYPT_COST", 4, 31),
		I18n:       I18nConfig{},
	}

	locRaw := l.str("DEFAULT_LOCALE")
	if locRaw != "" {
		loc, err := normalizeRequiredLocale(locRaw)
		if err != nil {
			l.errs = append(l.errs, err)
		} else {
			cfg.I18n.DefaultLocale = loc
		}
	}

	if len([]byte(cfg.JWT.Secret)) < 32 {
		l.errs = append(l.errs, fmt.Errorf("env JWT_SECRET must be at least 32 bytes"))
	}
	if len([]byte(cfg.Registration.OTPPepper)) < 32 {
		l.errs = append(l.errs, fmt.Errorf("env REGISTRATION_OTP_PEPPER must be at least 32 bytes"))
	}

	return cfg, l.joinedError()
}

// parseTrustedProxyCIDRs reads HTTP_TRUSTED_PROXY_CIDRS (optional). Missing env means trust no proxy CIDRs (nil).
// Empty value or only commas means nil. Entries may be CIDRs or bare IPs (normalized to /32 or /128).
func parseTrustedProxyCIDRs() ([]string, error) {
	raw, ok := os.LookupEnv("HTTP_TRUSTED_PROXY_CIDRS")
	if !ok {
		return nil, nil
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(p); err == nil {
			out = append(out, p)
			continue
		}
		if ip := net.ParseIP(p); ip != nil {
			if ip4 := ip.To4(); ip4 != nil {
				out = append(out, fmt.Sprintf("%s/32", ip4.String()))
			} else {
				out = append(out, fmt.Sprintf("%s/128", ip.String()))
			}
			continue
		}
		return nil, fmt.Errorf("HTTP_TRUSTED_PROXY_CIDRS: invalid entry %q", p)
	}
	return out, nil
}

type loader struct {
	errs []error
}

func (l *loader) joinedError() error {
	if len(l.errs) == 0 {
		return nil
	}
	return errors.Join(l.errs...)
}

func (l *loader) str(key string) string {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		l.errs = append(l.errs, fmt.Errorf("required env %q is not set (use a .env file or export variables)", key))
		return ""
	}
	return v
}

func (l *loader) parseInt(key string) (int, bool) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		l.errs = append(l.errs, fmt.Errorf("required env %q is not set (use a .env file or export variables)", key))
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("env %q must be an integer: %w", key, err))
		return 0, false
	}
	return n, true
}

func (l *loader) int(key string) int {
	n, _ := l.parseInt(key)
	return n
}

func (l *loader) intMin(key string, min int) int {
	n, ok := l.parseInt(key)
	if !ok {
		return 0
	}
	if n < min {
		l.errs = append(l.errs, fmt.Errorf("env %q must be >= %d", key, min))
	}
	return n
}

func (l *loader) intRange(key string, min, max int) int {
	n, ok := l.parseInt(key)
	if !ok {
		return 0
	}
	if n < min || n > max {
		l.errs = append(l.errs, fmt.Errorf("env %q must be between %d and %d inclusive", key, min, max))
	}
	return n
}

func (l *loader) duration(key string) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		l.errs = append(l.errs, fmt.Errorf("required env %q is not set (use a .env file or export variables)", key))
		return 0
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		l.errs = append(l.errs, fmt.Errorf("env %q must be a Go duration string: %w", key, err))
		return 0
	}
	return d
}

func (l *loader) csv(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		l.errs = append(l.errs, fmt.Errorf("required env %q is not set (use a .env file or export variables)", key))
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		l.errs = append(l.errs, fmt.Errorf("env %q must contain at least one non-empty broker/host", key))
		return nil
	}
	return out
}

func normalizeRedisKeyPrefix(p string) string {
	if p == "" {
		return ""
	}
	if !strings.HasSuffix(p, ":") {
		return p + ":"
	}
	return p
}

func normalizeRequiredLocale(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	switch v {
	case "zh", "zh-cn", "zh-hans", "zh_cn":
		return "zh", nil
	case "en", "en-us", "en_us":
		return "en", nil
	default:
		if strings.HasPrefix(v, "zh") {
			return "zh", nil
		}
		if v == "" {
			return "", fmt.Errorf("DEFAULT_LOCALE is empty")
		}
		return "", fmt.Errorf("DEFAULT_LOCALE must be en or zh (got %q)", v)
	}
}

type HTTPConfig struct {
	ReadHeaderTimeout   time.Duration
	ReadTimeout         time.Duration
	WriteTimeout        time.Duration
	IdleTimeout         time.Duration
	TrustedProxyCIDRs []string // nil = trust none (Gin SetTrustedProxies(nil))
}

type PGConfig struct {
	Host                 string
	Port                 int
	User                 string
	Password             string
	DBName               string
	SSLMode              string
	MaxOpenConnsPerCore  int
	MaxIdleConnsPerCore  int
	ConnMaxLifetimeSec   int
	ConnMaxIdleTimeSec   int
	MinTotalMaxOpenConns int
	MinTotalMaxIdleConns int
}

type RedisConfig struct {
	Addr                 string
	Password             string
	DB                   int // go-redis logical DB index; set REDIS_DB in .env (e.g. 0)
	PoolSizePerCore      int
	MinIdleConnsPerCore  int
	MinTotalPoolSize     int
	MinTotalMinIdleConns int
	ConnMaxIdleTimeSec   int
	ConnMaxLifetimeSec   int
}

type KafkaConfig struct {
	Brokers []string
}

// RateLimitConfig holds registration / verification rate limits (see .env.example RL_*).
type RateLimitConfig struct {
	RegisterPerIPWindowSec       int
	RegisterPerIPMax             int
	RegisterPerEmailWindowSec    int
	RegisterPerEmailMax          int
	VerifyPerIPWindowSec         int
	VerifyPerIPMax               int
	VerifyPerEmailWindowSec      int
	VerifyPerEmailMax            int
	ResendCooldownSec            int
	ResendMaxPerEmailPerDay      int
	ResendPerIPWindowSec         int
	ResendPerIPMax               int
	RegisterTicketPerIPWindowSec int
	RegisterTicketPerIPMax       int
	AuthLoginPerIPWindowSec      int
	AuthLoginPerIPMax            int
	AuthLoginPerEmailWindowSec   int
	AuthLoginPerEmailMax         int
	AuthRefreshPerIPWindowSec    int
	AuthRefreshPerIPMax          int
	AuthRefreshPerSubWindowSec   int
	AuthRefreshPerSubMax         int
	AuthLogoutPerIPWindowSec     int
	AuthLogoutPerIPMax           int
}

// JWTConfig holds HS256 signing secret and token TTLs in seconds (doc §11.9.8, §11.9.11).
type JWTConfig struct {
	Secret        string
	AccessTTLSec  int
	RefreshTTLSec int
}

// I18nConfig controls API error message language fallback (see .env.example DEFAULT_LOCALE).
type I18nConfig struct {
	DefaultLocale string
}

// RegistrationConfig holds registration-in-progress state in Redis (see .env.example REGISTRATION_*).
type RegistrationConfig struct {
	PendingVerificationTTLSec int
	PendingRedisKeyPrefix     string
	OTPPepper                 string
}
