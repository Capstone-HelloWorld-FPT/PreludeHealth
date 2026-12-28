// Package api wires platform primitives and all vertical feature slices onto net/http + Huma v2.
package api

import (
	"net/http"

	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/grafana/ai-sdk/providers/anthropic"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/accounts"
	"preludehealth/backend/internal/features/auditlogs"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/features/chat"
	"preludehealth/backend/internal/features/documents"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/features/permissions"
	"preludehealth/backend/internal/features/profile"
	"preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/ratelimit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

// New builds the HTTP handler and Huma API.
// Passing client == nil is supported so cmd/openapi can emit OpenAPI 3.1 without a database.
func New(cfg config.Config, client *ent.Client, embedder *guidelines.Embedder) (http.Handler, huma.API) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	humaCfg := huma.DefaultConfig(cfg.AppName+" API", "1.0.0")
	humaCfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	humaAPI := humago.New(mux, humaCfg)

	tokens := &authn.TokenIssuer{
		Secret:        cfg.JWTSecret,
		AccessTTL:     cfg.JWTAccessTTL,
		RefreshTTL:    cfg.JWTRefreshTTL,
		SecureCookies: cfg.IsProduction(),
	}
	authenticator := &authn.Authenticator{DB: client, Tokens: tokens}
	checker := &rbac.Checker{DB: client, SuperAdmins: cfg.SuperAdmins}
	mail := &mailer.Sender{
		From:         cfg.MailFrom,
		ResendAPIKey: cfg.ResendAPIKey,
		IsProduction: cfg.IsProduction(),
	}
	s3 := PrivateBucket(cfg)
	imgproxy := &storage.Imgproxy{
		URL:    cfg.ImgproxyURL,
		Key:    cfg.ImgproxyKey,
		Salt:   cfg.ImgproxySalt,
		Bucket: cfg.S3PrivateBucket,
	}
	limiter := ratelimit.New()

	authFeature := &auth.Feature{
		DB:      client,
		Tokens:  tokens,
		Checker: checker,
		Limiter: limiter,
		Mailer:  mail,
		OTPTTL:  cfg.OTPTTL,
	}

	publicAuth := huma.NewGroup(humaAPI, "/api/auth")
	authFeature.RegisterPublic(publicAuth)

	authed := huma.NewGroup(humaAPI, "/api")
	authed.UseMiddleware(authenticator.Middleware(humaAPI))
	authed.UseModifier(func(op *huma.Operation, next func(*huma.Operation)) {
		op.Security = []map[string][]string{{"bearer": {}}}
		next(op)
	})

	authFeature.RegisterAuthed(authed)
	(&profile.Feature{DB: client, Auth: authenticator, S3: s3, Imgproxy: imgproxy}).Register(authed, mux)
	(&permissions.Feature{DB: client, Checker: checker}).Register(authed)
	(&auditlogs.Feature{DB: client, Checker: checker}).Register(authed)
	(&roles.Feature{DB: client, Checker: checker}).Register(authed)
	(&accounts.Feature{DB: client, Checker: checker}).Register(authed)
	(&guidelines.Feature{DB: client, Checker: checker, Files: s3}).Register(authed, mux, authenticator)

	(&documents.Feature{DB: client, Checker: checker, Files: s3, CanProcess: cfg.AIAPIKey != ""}).Register(authed, mux, authenticator)

	assistant := &chat.Feature{
		Checker:  checker,
		Limiter:  limiter,
		Searcher: &guidelines.Searcher{DB: client, Embedder: embedder},
	}
	if cfg.AIAPIKey != "" {
		assistant.Model = anthropic.New(cfg.AIAPIKey, cfg.ChatModel,
			anthropic.WithRequestOptions(option.WithBaseURL(cfg.AIBaseURL)))
	}
	assistant.Register(mux, authenticator)

	return mux, humaAPI
}

// PrivateBucket is where guidelines' PDFs and avatars are stored.
func PrivateBucket(cfg config.Config) *storage.S3 {
	return &storage.S3{
		Endpoint:       cfg.S3Endpoint,
		PublicEndpoint: cfg.S3PublicEndpoint,
		Region:         cfg.S3Region,
		Bucket:         cfg.S3PrivateBucket,
		AccessKey:      cfg.S3AccessKey,
		SecretKey:      cfg.S3SecretKey,
	}
}
