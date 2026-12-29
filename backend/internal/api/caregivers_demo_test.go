package api_test

import (
	"slices"
	"testing"

	"preludehealth/backend/internal/demo"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
)

func TestOnlyTheDemoLinksRelativesAndOnlyOnADevelopersComputer(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	a.fakes.DecisionMaker = care.DecisionMaker{Kind: care.PatientDecides, MayConsentToData: true}
	relative := a.person()
	email := func(who person) string { return a.db.Account.GetX(ctx, who.id).Email }
	cfg := config.Config{
		AppEnv: "local", DemoParts: []string{config.DemoCaregivers, config.DemoConsents},
		DemoAgreedPurposes: []string{"sharing"},
		DemoCaregiverLinks: []string{email(relative) + ":" + email(patient.account) + ":roadmap+ask_ai", "not a link"},
	}
	connected := func(cfg config.Config) *care.Ports {
		ports := a.fakes.ports()
		demo.Connect(cfg, &ports)
		return &ports
	}

	ports := connected(cfg)
	links, err := ports.Caregivers.LinksOf(ctx, a.db, relative.id)
	a.noError(err)
	a.check(len(links) == 1 && links[0].PatientID == patient.patient.ID, "the relative is not linked")
	a.check(links[0].Opens(care.AskAIGroup) && !links[0].Opens(care.RecordGroup), "the wrong groups are open")
	seeing, err := ports.Caregivers.WhoMaySee(ctx, a.db, patient.patient.ID, care.RoadmapGroup)
	a.noError(err)
	a.check(slices.Equal(seeing, []int64{relative.id}), "the relative doesn't see the roadmap")

	withoutSharing := cfg
	withoutSharing.DemoAgreedPurposes = nil
	ports = connected(withoutSharing)
	seeing, err = ports.Caregivers.WhoMaySee(ctx, a.db, patient.patient.ID, care.RoadmapGroup)
	a.noError(err)
	a.check(len(seeing) == 0, "the roadmap is seen without consent to share")
	linked, err := ports.Caregivers.LinkedTo(ctx, a.db, patient.patient.ID)
	a.noError(err)
	a.check(slices.Equal(linked, []int64{relative.id}), "an emergency would not reach the relative")

	for _, unlinked := range []config.Config{
		{AppEnv: "local", DemoParts: []string{config.DemoCaregivers}},
		{AppEnv: "production", DemoParts: cfg.DemoParts, DemoCaregiverLinks: cfg.DemoCaregiverLinks},
	} {
		linked, err := connected(unlinked).Caregivers.LinkedTo(ctx, a.db, patient.patient.ID)
		a.noError(err)
		a.check(len(linked) == 0, "somebody is linked who shouldn't be")
	}
}
