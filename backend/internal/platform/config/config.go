package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

const DemoDaysOff = "days_off"

const DemoConsents = "consents"

const DemoCaregivers = "caregivers"

const DemoSuggester = "suggester"

var demoParts = []string{DemoDaysOff, DemoConsents, DemoCaregivers, DemoSuggester}

type Config struct {
	AppName string `env:"APP_NAME" envDefault:"PreludeHealth"`
	AppEnv  string `env:"APP_ENV" envDefault:"local"`
	AppURL  string `env:"APP_URL" envDefault:"http://localhost:8000"`
	// WebURL is the web app that emails link to.
	WebURL      string   `env:"WEB_URL"`
	ListenAddr  string   `env:"LISTEN_ADDR" envDefault:":8000"`
	SuperAdmins []string `env:"SUPER_ADMINS" envSeparator:","`

	DatabaseURL string `env:"DATABASE_URL" envDefault:"postgres://postgres:postgres@127.0.0.1:5432/prelude?sslmode=disable"`

	JWTSecret           string `env:"JWT_SECRET"`
	JWTAccessTTLMinutes int    `env:"JWT_ACCESS_TTL_MINUTES" envDefault:"15"`
	JWTRefreshTTLDays   int    `env:"JWT_REFRESH_TTL_DAYS" envDefault:"30"`
	OTPTTLMinutes       int    `env:"EMAIL_OTP_TTL_MINUTES" envDefault:"5"`

	JWTAccessTTL  time.Duration `env:"-"`
	JWTRefreshTTL time.Duration `env:"-"`
	OTPTTL        time.Duration `env:"-"`

	MailFrom     string `env:"MAIL_FROM_ADDRESS" envDefault:"no-reply@prelude.local"`
	ResendAPIKey string `env:"RESEND_API_KEY"`

	S3Endpoint       string `env:"S3_ENDPOINT" envDefault:"http://127.0.0.1:8333"`
	S3PublicEndpoint string `env:"S3_PUBLIC_ENDPOINT"`
	S3Region         string `env:"S3_REGION" envDefault:"us-east-1"`
	S3PrivateBucket  string `env:"S3_PRIVATE_BUCKET" envDefault:"prelude-private"`
	S3AccessKey      string `env:"S3_ACCESS_KEY" envDefault:"prelude-local"`
	S3SecretKey      string `env:"S3_SECRET_KEY" envDefault:"prelude-local-secret"`

	ImgproxyURL  string `env:"IMGPROXY_URL" envDefault:"http://127.0.0.1:8080"`
	ImgproxyKey  string `env:"IMGPROXY_KEY"`
	ImgproxySalt string `env:"IMGPROXY_SALT"`

	// AIAPIKey is empty when the chat is off, PDFs can't be read and guidelines can't be published.
	AIAPIKey string `env:"AI_API_KEY"`
	// AIBaseURL serves Anthropic's Messages API under /v1, and /v1/embeddings, as Vercel AI Gateway does.
	AIBaseURL string `env:"AI_BASE_URL" envDefault:"https://ai-gateway.vercel.sh"`
	// ChatModel answers in the chat.
	ChatModel string `env:"CHAT_MODEL" envDefault:"anthropic/claude-haiku-5.5"`
	// OCRModel reads the pages of uploaded PDFs, in batches.
	OCRModel string `env:"OCR_MODEL" envDefault:"anthropic/claude-haiku-5.5"`
	// EmbeddingsModel makes the vectors that guidelines are searched with, of 1024 numbers each.
	EmbeddingsModel string `env:"EMBEDDINGS_MODEL" envDefault:"google/gemini-embedding-2"`

	AIApprovedProviders []string `env:"AI_APPROVED_PROVIDERS" envSeparator:","`

	DemoParts          []string `env:"DEMO_PARTS" envSeparator:","`
	DemoAgreedPurposes []string `env:"DEMO_AGREED_PURPOSES" envSeparator:","`
	DemoCaregiverLinks []string `env:"DEMO_CAREGIVER_LINKS" envSeparator:","`
}

func Load() (Config, error) {
	_ = godotenv.Load()

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		return Config{}, err
	}
	cfg.JWTAccessTTL = time.Duration(cfg.JWTAccessTTLMinutes) * time.Minute
	cfg.JWTRefreshTTL = time.Duration(cfg.JWTRefreshTTLDays) * 24 * time.Hour
	cfg.OTPTTL = time.Duration(cfg.OTPTTLMinutes) * time.Minute
	if cfg.S3PublicEndpoint == "" {
		cfg.S3PublicEndpoint = cfg.S3Endpoint
	}
	if cfg.WebURL == "" && !cfg.IsProduction() {
		cfg.WebURL = "http://localhost:3000"
	}
	cfg.SuperAdmins = trimmed(cfg.SuperAdmins)
	cfg.AIApprovedProviders = trimmed(cfg.AIApprovedProviders)
	cfg.DemoParts = trimmed(cfg.DemoParts)
	cfg.DemoAgreedPurposes = trimmed(cfg.DemoAgreedPurposes)
	cfg.DemoCaregiverLinks = trimmed(cfg.DemoCaregiverLinks)
	return cfg, nil
}

func (c Config) MayCallAI(model string) bool {
	if c.AIAPIKey == "" || model == "" {
		return false
	}
	return slices.Contains(c.AIApprovedProviders, ProviderOf(model))
}

func ProviderOf(model string) string {
	provider, _, _ := strings.Cut(model, "/")
	return provider
}

func trimmed(list []string) []string {
	var kept []string
	for _, item := range list {
		if item = strings.TrimSpace(item); item != "" {
			kept = append(kept, item)
		}
	}
	return kept
}

// Validate refuses settings the server can't run safely with. It has no fallback for JWT_SECRET: this repository is
// public, so a default secret would let anyone sign a token for any account.
func (c Config) Validate() error {
	if len(c.JWTSecret) < 32 {
		return errors.New("config: JWT_SECRET must have at least 32 characters; create one with `openssl rand -hex 32`")
	}
	if len(c.DemoParts) > 0 && c.AppEnv != "local" {
		return errors.New("config: DEMO_PARTS only works with APP_ENV=local")
	}
	for _, part := range c.DemoParts {
		if !slices.Contains(demoParts, part) {
			return fmt.Errorf("config: DEMO_PARTS has an unknown part %q", part)
		}
	}
	return nil
}

func (c Config) IsProduction() bool {
	return strings.EqualFold(c.AppEnv, "production")
}
