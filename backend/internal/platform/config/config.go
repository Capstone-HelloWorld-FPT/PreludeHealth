package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppName     string
	AppEnv      string
	AppURL      string
	ListenAddr  string
	SuperAdmins []string

	DatabaseURL string

	JWTSecret     string
	JWTAccessTTL  time.Duration
	JWTRefreshTTL time.Duration
	OTPTTL        time.Duration

	MailFrom     string
	ResendAPIKey string

	S3Endpoint       string
	S3PublicEndpoint string
	S3Region         string
	S3PrivateBucket  string
	S3AccessKey      string
	S3SecretKey      string

	ImgproxyURL  string
	ImgproxyKey  string
	ImgproxySalt string

	// OpenAIAPIKey is empty when the chat is off and guidelines can't be published.
	OpenAIAPIKey string
	// OpenAIModel answers in the chat. It must be able to call tools.
	OpenAIModel   string
	OpenAIBaseURL string
	// EmbeddingsModel makes the vectors that guidelines are searched with, of 1024 numbers each.
	EmbeddingsModel string
}

func Load() Config {
	_ = godotenv.Load()

	s3Endpoint := envStr("S3_ENDPOINT", "http://127.0.0.1:8333")
	return Config{
		AppName:     envStr("APP_NAME", "PreludeHealth"),
		AppEnv:      envStr("APP_ENV", "local"),
		AppURL:      envStr("APP_URL", "http://localhost:8000"),
		ListenAddr:  envStr("LISTEN_ADDR", ":8000"),
		SuperAdmins: envList("SUPER_ADMINS"),

		DatabaseURL: envStr("DATABASE_URL", "postgres://postgres:postgres@127.0.0.1:5432/prelude?sslmode=disable"),

		JWTSecret:     envStr("JWT_SECRET", ""),
		JWTAccessTTL:  time.Duration(envInt("JWT_ACCESS_TTL_MINUTES", 15)) * time.Minute,
		JWTRefreshTTL: time.Duration(envInt("JWT_REFRESH_TTL_DAYS", 30)) * 24 * time.Hour,
		OTPTTL:        time.Duration(envInt("EMAIL_OTP_TTL_MINUTES", 5)) * time.Minute,

		MailFrom:     envStr("MAIL_FROM_ADDRESS", "no-reply@prelude.local"),
		ResendAPIKey: envStr("RESEND_API_KEY", ""),

		S3Endpoint:       s3Endpoint,
		S3PublicEndpoint: envStr("S3_PUBLIC_ENDPOINT", s3Endpoint),
		S3Region:         envStr("S3_REGION", "us-east-1"),
		S3PrivateBucket:  envStr("S3_PRIVATE_BUCKET", "prelude-private"),
		S3AccessKey:      envStr("S3_ACCESS_KEY", "prelude-local"),
		S3SecretKey:      envStr("S3_SECRET_KEY", "prelude-local-secret"),

		ImgproxyURL:  envStr("IMGPROXY_URL", "http://127.0.0.1:8080"),
		ImgproxyKey:  envStr("IMGPROXY_KEY", ""),
		ImgproxySalt: envStr("IMGPROXY_SALT", ""),

		OpenAIAPIKey:    envStr("OPENAI_API_KEY", ""),
		OpenAIModel:     envStr("OPENAI_MODEL", "gpt-4o-mini"),
		OpenAIBaseURL:   envStr("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		EmbeddingsModel: envStr("EMBEDDINGS_MODEL", "google/gemini-embedding-2"),
	}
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

func envStr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return v
}

func envList(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	var out []string
	for part := range strings.SplitSeq(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
