package api_test

import (
	"errors"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/internal/api"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

var unrecordedPurposes = []care.Purpose{care.ChatPurpose, care.SharingPurpose, care.AISuggestionsPurpose, care.VideoPurpose}

func (t *treated) consentsConnectedBy(cfg config.Config) func(care.Purpose) (bool, error) {
	clinic := api.NewClinic(cfg, t.db)
	return func(purpose care.Purpose) (bool, error) {
		return clinic.Consents.Agrees(ctx, t.db, t.patient.ID, purpose)
	}
}

func TestARealClinicMakesNothingUpEvenWithDemoSettings(t *testing.T) {
	p := deciding(t)
	evenWithDemoSettings := p.consentsConnectedBy(config.Config{
		AppEnv: "production", DemoParts: []string{config.DemoConsents}, DemoAgreedPurposes: []string{"chat"},
	})

	for _, purpose := range unrecordedPurposes {
		var refusal huma.StatusError
		if _, err := evenWithDemoSettings(purpose); !errors.As(err, &refusal) || refusal.GetStatus() != http.StatusServiceUnavailable {
			t.Errorf("%s: %v, not a 503", purpose, err)
		}
	}

	isAgreed, err := evenWithDemoSettings(care.UseAppPurpose)
	p.check(!isAgreed && err == nil, "nobody agreed to the application yet")
	p.patient.Update().SetAppAgreedAt(p.clinic.Clock()).ExecX(ctx)
	isAgreed, err = evenWithDemoSettings(care.UseAppPurpose)
	p.check(isAgreed && err == nil, "what the reception recorded was not read")
}

func TestADemoOnlySaysYesToWhatItWasTold(t *testing.T) {
	p := deciding(t)
	demo := config.Config{AppEnv: "local", DemoParts: []string{config.DemoConsents}}
	isAgreedTo := func(agrees func(care.Purpose) (bool, error), purpose care.Purpose) bool {
		t.Helper()
		isAgreed, err := agrees(purpose)
		if err != nil {
			t.Fatal(err)
		}
		return isAgreed
	}

	nothing := p.consentsConnectedBy(demo)
	for _, purpose := range unrecordedPurposes {
		p.check(!isAgreedTo(nothing, purpose), "a demo with no purposes agreed to one")
	}

	demo.DemoAgreedPurposes = []string{"chat", "app"}
	chatOnly := p.consentsConnectedBy(demo)
	for _, purpose := range unrecordedPurposes {
		p.check(isAgreedTo(chatOnly, purpose) == (purpose == care.ChatPurpose), "a demo agreed to the wrong purposes")
	}
	p.check(!isAgreedTo(chatOnly, care.UseAppPurpose), "a demo made up the use of the application")

	p.patient.Update().SetContactName("Trần Văn Bình").ExecX(ctx)
	p.check(!isAgreedTo(chatOnly, care.ChatPurpose), "a demo agreed for somebody who only signs for the treatment")
}
