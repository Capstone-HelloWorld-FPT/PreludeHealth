package patients

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/care"
)

var today = care.ParseDay("2026-12-29")

func at(day string) time.Time { return care.ParseDay(day).Add(5 * time.Hour) }

func bornOn(day string) *ent.Patient {
	born := care.ParseDay(day)
	return &ent.Patient{DateOfBirth: &born, CreatedAt: at("2026-12-01")}
}

func adult() *ent.Patient { return bornOn("1958-04-12") }
func child() *ent.Patient { return bornOn("2016-04-12") }

func with(person *ent.Patient, contact string, kind patient.ContactKind) *ent.Patient {
	person.ContactName, person.ContactKind = &contact, &kind
	return person
}

func flagged(person *ent.Patient) *ent.Patient {
	since := at("2026-12-20")
	person.CapacityFlaggedAt = &since
	return person
}

func registered(person *ent.Patient, day string) *ent.Patient {
	person.CreatedAt = at(day)
	return person
}

func named(kind representative.Kind, paper representative.PaperKind) *ent.Representative {
	return &ent.Representative{ID: uuid.New(), Kind: &kind, PaperKind: &paper, CreatedAt: at("2026-12-10")}
}

func assessed(canDecide bool, day string) *ent.CapacityAssessment {
	return &ent.CapacityAssessment{CanDecide: canDecide, AssessedAt: at(day)}
}

func TestWhoDecides(t *testing.T) {
	const relative, volunteer = patient.ContactKindRelative, patient.ContactKindVolunteer
	guardian := func() *ent.Representative {
		return named(representative.KindLegal, representative.PaperKindGuardianshipDecision)
	}
	parent := func() *ent.Representative {
		return named(representative.KindLegal, representative.PaperKindBirthCertificate)
	}
	familys := func() *ent.Representative {
		return named(representative.KindFamilyChosen, representative.PaperKindFamilyLetter)
	}
	own := func() *ent.Representative {
		return named(representative.KindPatientChosen, representative.PaperKindPatientLetter)
	}
	legacy := &ent.Representative{ID: uuid.New(), CreatedAt: at("2026-12-10")}
	turnedToday, turnsTomorrow := "2008-12-29", "2008-12-30"

	const (
		byPatient        = care.PatientDecides
		byRepresentative = care.RepresentativeDecides
		byRelative       = care.TemporarySignerDecides
		byClinic         = care.ClinicDecides
		byNobody         = care.NobodyDecidesYet
	)
	for name, it := range map[string]struct {
		person     *ent.Patient
		named      *ent.Representative
		assessment *ent.CapacityAssessment
		decides    care.DecisionMakerKind
		isPending  bool
	}{
		"a child with a parent's papers":           {child(), parent(), nil, byRepresentative, false},
		"a child with an organization":             {child(), named("organization", "organization_letter"), nil, byRepresentative, false},
		"a child with somebody from before kinds":  {child(), legacy, nil, byRepresentative, false},
		"a child whose family chose somebody":      {child(), familys(), nil, byClinic, false},
		"a child with a relative":                  {with(child(), "Bình", relative), nil, nil, byRelative, false},
		"a child with a volunteer":                 {with(child(), "Bình", volunteer), nil, nil, byClinic, false},
		"a child alone":                            {child(), nil, nil, byClinic, false},
		"a flagged child":                          {flagged(child()), nil, nil, byClinic, false},
		"the day before 18":                        {bornOn(turnsTomorrow), nil, nil, byClinic, false},
		"18 today":                                 {bornOn(turnedToday), nil, nil, byNobody, true},
		"18 today, with a parent's papers":         {bornOn(turnedToday), parent(), nil, byRepresentative, true},
		"18 today, with a guardian of the child":   {bornOn(turnedToday), guardian(), nil, byRepresentative, true},
		"18 today, assessed as a child":            {bornOn(turnedToday), nil, assessed(true, "2026-12-28"), byNobody, true},
		"18 today, assessed today":                 {bornOn(turnedToday), nil, assessed(true, "2026-12-29"), byPatient, false},
		"registered on the 18th birthday":          {registered(bornOn(turnedToday), "2026-12-29"), nil, nil, byPatient, false},
		"an adult":                                 {adult(), nil, nil, byPatient, false},
		"without a birth date":                     {&ent.Patient{CreatedAt: at("2026-12-01")}, nil, nil, byPatient, false},
		"an adult with a volunteer":                {with(adult(), "Bình", volunteer), nil, nil, byPatient, false},
		"an adult with a guardian":                 {adult(), guardian(), nil, byRepresentative, false},
		"a flagged adult with a court's decision":  {flagged(adult()), named("legal", "court_decision"), nil, byRepresentative, false},
		"a flagged adult":                          {flagged(adult()), nil, nil, byNobody, true},
		"a flagged adult with a relative":          {flagged(with(adult(), "Bình", relative)), nil, nil, byRelative, true},
		"a flagged adult who chose somebody":       {flagged(adult()), own(), nil, byRepresentative, true},
		"flagged again after an assessment":        {flagged(adult()), nil, assessed(true, "2026-12-10"), byNobody, true},
		"an adult with a relative, not assessed":   {with(adult(), "Bình", relative), nil, nil, byRelative, true},
		"an adult with a relative, who can decide": {with(adult(), "Bình", relative), nil, assessed(true, "2026-12-10"), byPatient, false},
		"an adult with a relative, who can't":      {with(adult(), "Bình", relative), nil, assessed(false, "2026-12-10"), byRelative, false},
		"who can't, with somebody chosen":          {with(adult(), "Bình", relative), familys(), assessed(false, "2026-12-10"), byRepresentative, false},
		"who can't, with a volunteer":              {with(adult(), "Bình", volunteer), nil, assessed(false, "2026-12-10"), byClinic, false},
		"who can't, alone":                         {adult(), nil, assessed(false, "2026-12-10"), byClinic, false},
		"somebody from before kinds":               {adult(), legacy, nil, byRepresentative, false},
		"who chose somebody ahead":                 {adult(), own(), nil, byPatient, false},
		"who gave a power of attorney":             {adult(), named("legal", "power_of_attorney"), nil, byPatient, false},
	} {
		maker := decisionMakerOf(it.person, it.named, it.assessment, today)
		if maker.Kind != it.decides || maker.IsCapacityPending != it.isPending {
			t.Errorf("%s: got %s, pending %v", name, maker.Kind, maker.IsCapacityPending)
		}
		if maker.Kind == byRepresentative && maker.RepresentativeID != it.named.ID {
			t.Errorf("%s: another representative", name)
		}
	}
}

func TestSomebodyBornOnALeapDayTurns18(t *testing.T) {
	person := bornOn("2008-02-29")
	if !isUnderAge(person, care.ParseDay("2026-02-28")) || isUnderAge(person, care.ParseDay("2026-03-01")) {
		t.Error("a patient born on 29 February turns 18 on 1 March")
	}
}

func TestOnlyThePatientOrTheLawConsentsToTheUseOfData(t *testing.T) {
	cannotDecide := assessed(false, "2026-12-10")
	allowed := map[bool][]representative.PaperKind{
		true:  {"birth_certificate", "guardianship_decision", "court_decision"},
		false: {"guardianship_decision", "court_decision"},
	}
	papers := []representative.PaperKind{
		"patient_letter", "family_letter", "power_of_attorney", "birth_certificate", "guardianship_decision",
		"court_decision", "organization_letter",
	}
	for isChild, legal := range allowed {
		person := adult()
		if isChild {
			person = child()
		}
		isLegal := map[representative.PaperKind]bool{}
		for _, paper := range legal {
			isLegal[paper] = true
		}
		for _, paper := range papers {
			maker := decisionMakerOf(person, named(representative.KindLegal, paper), cannotDecide, today)
			if maker.Kind != care.RepresentativeDecides || maker.MayConsentToData != isLegal[paper] {
				t.Errorf("child %v, %s: %+v", isChild, paper, maker)
			}
		}
	}

	if !decisionMakerOf(adult(), nil, nil, today).MayConsentToData {
		t.Error("a patient who decides may consent")
	}
	for name, person := range map[string]*ent.Patient{
		"a relative": with(child(), "Bình", patient.ContactKindRelative), "the clinic": child(), "nobody": flagged(adult()),
	} {
		if decisionMakerOf(person, nil, nil, today).MayConsentToData {
			t.Errorf("%s may not consent to the use of data", name)
		}
	}
	grownUp := bornOn("2008-12-29")
	if decisionMakerOf(grownUp, named("legal", "birth_certificate"), nil, today).MayConsentToData {
		t.Error("a parent may not consent for somebody who turned 18")
	}
}
