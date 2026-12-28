package config

import (
	"errors"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	AppName     string   `env:"APP_NAME" envDefault:"PreludeHealth"`
	AppEnv      string   `env:"APP_ENV" envDefault:"local"`
	AppURL      string   `env:"APP_URL" envDefault:"http://localhost:8000"`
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

	// OpenAIAPIKey is empty when the chat is off and guidelines can't be published.
	OpenAIAPIKey string `env:"OPENAI_API_KEY"`
	// OpenAIModel answers in the chat. It must be able to call tools.
	OpenAIModel   string `env:"OPENAI_MODEL" envDefault:"gpt-4o-mini"`
	OpenAIBaseURL string `env:"OPENAI_BASE_URL" envDefault:"https://api.openai.com/v1"`
	// EmbeddingsModel makes the vectors that guidelines are searched with, of 1024 numbers each.
	EmbeddingsModel string `env:"EMBEDDINGS_MODEL" envDefault:"google/gemini-embedding-2"`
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
	var admins []string
	for _, a := range cfg.SuperAdmins {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			admins = append(admins, trimmed)
		}
	}
	cfg.SuperAdmins = admins
	return cfg, nil
}

// Validate refuses settings the server can't run safely with. It has no fallback for JWT_SECRET: this repository is
// public, so a default secret would let anyone sign a token for any account.
func (c Config) Validate() error {
	if len(c.JWTSecret) < 32 {
		return errors.New("config: JWT_SECRET must have at least 32 characters; create one with `openssl rand -hex 32`")
	}
	return nil
}

func (c Config) IsProduction() bool {
	return strings.EqualFold(c.AppEnv, "production")
}
