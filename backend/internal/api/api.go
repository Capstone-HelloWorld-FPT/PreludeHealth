// Package api wires platform primitives and all vertical feature slices onto net/http + Huma v2.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/grafana/ai-sdk/providers/anthropic"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/demo"
	"preludehealth/backend/internal/features/accounts"
	"preludehealth/backend/internal/features/auditlogs"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/features/caregivers"
	"preludehealth/backend/internal/features/chat"
	"preludehealth/backend/internal/features/clinicsettings"
	"preludehealth/backend/internal/features/complaints"
	"preludehealth/backend/internal/features/databreaches"
	"preludehealth/backend/internal/features/datarequests"
	"preludehealth/backend/internal/features/delegations"
	"preludehealth/backend/internal/features/documents"
	"preludehealth/backend/internal/features/downtime"
	"preludehealth/backend/internal/features/exercises"
	"preludehealth/backend/internal/features/exercisevideos"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/features/incidents"
	"preludehealth/backend/internal/features/notifications"
	"preludehealth/backend/internal/features/outages"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/features/permissions"
	"preludehealth/backend/internal/features/profile"
	"preludehealth/backend/internal/features/roles"
	"preludehealth/backend/internal/features/shifts"
	"preludehealth/backend/internal/features/staffing"
	"preludehealth/backend/internal/features/terms"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/features/uploads"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/mailer"
	"preludehealth/backend/internal/platform/ratelimit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/settings"
	"preludehealth/backend/internal/platform/storage"
)

// New builds the HTTP handler and Huma API.
// Passing client == nil is supported so cmd/openapi can emit OpenAPI 3.1 without a database.
func New(cfg config.Config, client *ent.Client, embedder *guidelines.Embedder, clinic *care.Clinic) (http.Handler, huma.API) {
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
		SecureCookies: cfg.IsProduction(),
	}
	checker := clinic.Checker
	termsFeature := &terms.Feature{Clinic: clinic}
	authenticator := &authn.Authenticator{
		DB: client, Tokens: tokens, Checker: checker,
		IdleMinutes: func(ctx context.Context) (int, error) {
			return settings.Number(ctx, client, "staff_idle_minutes")
		},
		OwesTerms: func(ctx context.Context, acc *ent.Account) (bool, error) {
			due, err := termsFeature.Due(ctx, acc)
			return due != nil, err
		},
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
		Mailer:  newMailer(cfg),
		OTPTTL:  cfg.OTPTTL,
		Now:     clinic.Now,
	}

	publicAuth := huma.NewGroup(humaAPI, "/api/auth")
	authFeature.RegisterPublic(publicAuth)
	termsFeature.RegisterPublic(huma.NewGroup(humaAPI, "/api"))

	authed := huma.NewGroup(humaAPI, "/api")
	authed.UseMiddleware(authenticator.Middleware(humaAPI))
	authed.UseModifier(func(op *huma.Operation, next func(*huma.Operation)) {
		op.Security = []map[string][]string{{"bearer": {}}}
		next(op)
	})

	authFeature.RegisterAuthed(authed)
	termsFeature.Register(authed)
	(&profile.Feature{DB: client, Auth: authenticator, S3: s3, Imgproxy: imgproxy}).Register(authed, mux)
	(&permissions.Feature{DB: client, Checker: checker}).Register(authed)
	(&auditlogs.Feature{DB: client, Checker: checker}).Register(authed)
	(&roles.Feature{DB: client, Checker: checker}).Register(authed)
	passwords := &auth.PasswordLinks{DB: client, Limiter: limiter, Mailer: newMailer(cfg), WebURL: cfg.WebURL}
	(&accounts.Feature{DB: client, Checker: checker, Passwords: passwords, Clinic: clinic}).Register(authed)
	library := &guidelines.Feature{DB: client, Checker: checker, Files: s3, OnChange: SourceWatcher(clinic)}
	library.Register(authed, mux, authenticator)
	(&documents.Feature{DB: client, Checker: checker, Files: s3, CanProcess: cfg.MayCallAI(cfg.OCRModel)}).Register(authed, mux, authenticator)

	(&clinicsettings.Feature{Clinic: clinic}).Register(authed)
	(&notifications.Feature{DB: client, Now: clinic.Now}).Register(authed)
	(&databreaches.Feature{Clinic: clinic}).Register(authed)
	(&incidents.Feature{Clinic: clinic}).Register(authed)
	(&outages.Feature{Clinic: clinic}).Register(authed)
	(&downtime.Feature{Clinic: clinic}).Register(authed)
	(&caregivers.Feature{Clinic: clinic}).Register(authed)
	(&complaints.Feature{Clinic: clinic}).Register(authed)
	(&datarequests.Feature{Clinic: clinic, Avatars: s3}).Register(authed)
	(&delegations.Feature{Clinic: clinic}).Register(authed)
	(&patients.Feature{Clinic: clinic, Passwords: passwords}).Register(authed)
	(&shifts.Feature{Clinic: clinic}).Register(authed)
	(&exercises.Feature{Clinic: clinic}).Register(authed)
	(&uploads.Feature{Clinic: clinic, Bucket: s3}).Register(mux, authenticator)
	(&exercisevideos.Feature{Clinic: clinic, Bucket: s3}).Register(mux, authenticator)
	searcher := &guidelines.Searcher{DB: client, Embedder: embedder}
	treating := &treatment.Feature{Clinic: clinic, MayCallAI: cfg.MayCallAI}
	maySearchByMeaning := cfg.MayCallAI(cfg.EmbeddingsModel)
	if maySearchByMeaning {
		treating.Library = searcher
	}
	treating.Register(authed)
	visits := &bookings.Feature{Clinic: clinic}
	visits.Register(authed)
	(&staffing.Feature{Clinic: clinic, Bookings: visits, Treatment: treating}).Register(authed)

	assistant := &chat.Feature{
		Clinic:   clinic,
		Checker:  checker,
		Limiter:  limiter,
		Searcher: searcher,
	}
	if maySearchByMeaning && cfg.MayCallAI(cfg.ChatModel) {
		assistant.Model = anthropic.New(cfg.AIAPIKey, cfg.ChatModel,
			anthropic.WithRequestOptions(option.WithBaseURL(cfg.AIBaseURL)))
	}
	assistant.Register(mux, authenticator)
	assistant.RegisterAPI(authed)

	return mux, humaAPI
}

// NewClinic is what the slices about treatment share. Connect each part of care.Ports here once it is built; until then,
// what needs it answers 503.
func NewClinic(cfg config.Config, client *ent.Client) *care.Clinic {
	ports := care.Unconnected()
	ports.Shifts, ports.DaysOff = shifts.Calendar{}, shifts.DaysOff{}
	ports.Consents = patients.Consents{DB: client, Clock: time.Now, Mailer: newMailer(cfg), CodeTTL: cfg.OTPTTL}
	ports.DecisionMakers = patients.DecisionMakers{Clock: time.Now}
	ports.ExerciseFits, ports.Files = exercises.Fits{}, uploads.Files{}
	clinic := &care.Clinic{
		DB: client, Checker: &rbac.Checker{DB: client, SuperAdmins: cfg.SuperAdmins}, Clock: time.Now,
	}
	ports.Caregivers = caregivers.Links{Clinic: clinic}
	demo.Connect(cfg, &ports)
	clinic.Ports = ports
	return clinic
}

func newMailer(cfg config.Config) *mailer.Sender {
	return &mailer.Sender{From: cfg.MailFrom, ResendAPIKey: cfg.ResendAPIKey, IsProduction: cfg.IsProduction()}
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
