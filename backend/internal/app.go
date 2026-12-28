package internal

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	openaicompatible "github.com/grafana/ai-sdk/providers/openai-compatible"

	"preludehealth/backend/ent"
	faccounts "preludehealth/backend/internal/features/accounts"
	fauth "preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/features/chat"
	"preludehealth/backend/internal/features/guidelines"
	fperms "preludehealth/backend/internal/features/permissions"
	"preludehealth/backend/internal/features/profile"
	"preludehealth/backend/internal/features/roles"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

// NewApp wires platform primitives and all vertical feature slices onto net/http + Huma v2.
// Passing client == nil is supported so cmd/openapi can emit OpenAPI 3.1 without a database.
func NewApp(cfg config.Config, client *ent.Client, embedder *guidelines.Embedder) (http.Handler, huma.API) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /up", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	humaCfg := huma.DefaultConfig(cfg.AppName+" API", "1.0.0")
	humaCfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		"bearer": {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	api := humago.New(mux, humaCfg)

	tokens := &pauth.TokenIssuer{
		Secret:        cfg.JWTSecret,
		AccessTTL:     cfg.JWTAccessTTL,
		RefreshTTL:    cfg.JWTRefreshTTL,
		SecureCookies: cfg.IsProduction(),
	}
	authenticator := &pauth.Authenticator{DB: client, Tokens: tokens}
	checker := &rbac.Checker{DB: client, SuperAdmins: cfg.SuperAdmins}
	mail := &mailer.Sender{
		From:         cfg.MailFrom,
		ResendAPIKey: cfg.ResendAPIKey,
		IsProduction: cfg.IsProduction(),
	}
	s3 := &storage.S3Signer{
		Endpoint:       cfg.S3Endpoint,
		PublicEndpoint: cfg.S3PublicEndpoint,
		Region:         cfg.S3Region,
		Bucket:         cfg.S3PrivateBucket,
		AccessKey:      cfg.S3AccessKey,
		SecretKey:      cfg.S3SecretKey,
	}
	imgproxy := &storage.Imgproxy{
		URL:    cfg.ImgproxyURL,
		Key:    cfg.ImgproxyKey,
		Salt:   cfg.ImgproxySalt,
		Bucket: cfg.S3PrivateBucket,
	}

	limiter := pauth.NewRateLimiter()

	authFeature := &fauth.Feature{
		DB:      client,
		Tokens:  tokens,
		Checker: checker,
		Limiter: limiter,
		Mailer:  mail,
		OTPTTL:  cfg.OTPTTL,
	}

	publicAuth := huma.NewGroup(api, "/api/auth")
	authFeature.RegisterPublic(publicAuth)

	authed := huma.NewGroup(api, "/api")
	authed.UseMiddleware(authenticator.Middleware(api))
	authed.UseModifier(func(op *huma.Operation, next func(*huma.Operation)) {
		op.Security = []map[string][]string{{"bearer": {}}}
		next(op)
	})

	authFeature.RegisterAuthed(authed)
	profile.Register(authed, mux, client, authenticator, s3, imgproxy)
	fperms.Register(authed, client, checker)
	roles.Register(authed, client, checker)
	faccounts.Register(authed, client, checker)
	guidelines.Register(authed, mux, authenticator, &guidelines.Feature{DB: client, Checker: checker, Files: s3})

	assistant := &chat.Feature{
		Checker: checker, Limiter: limiter, Searcher: &guidelines.Searcher{DB: client, Embedder: embedder},
	}
	if cfg.OpenAIAPIKey != "" {
		assistant.Model = openaicompatible.New(cfg.OpenAIModel,
			openaicompatible.WithBaseURL(cfg.OpenAIBaseURL), openaicompatible.WithAPIKey(cfg.OpenAIAPIKey))
	}
	chat.Register(mux, authenticator, assistant)

	return mux, api
}
