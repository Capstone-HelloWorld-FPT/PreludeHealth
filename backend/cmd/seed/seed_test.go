package main

import (
	"context"
	"testing"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/features/exercises"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/dbtest"
)

func TestSeedingAgainOnlyAddsNewDays(t *testing.T) {
	client, _ := dbtest.New(t)
	ctx := context.Background()
	count := func(db *ent.Client) [6]int {
		return [6]int{db.Account.Query().CountX(ctx), db.Patient.Query().CountX(ctx), db.Shift.Query().CountX(ctx),
			db.Visit.Query().CountX(ctx) + db.TherapySession.Query().CountX(ctx),
			db.ClinicalRecord.Query().CountX(ctx), db.TreatmentConsent.Query().CountX(ctx)}
	}
	seed := func(now time.Time) [6]int {
		t.Helper()
		s := &seeder{ctx: ctx, db: client, now: now, password: "hash"}
		if err := s.people(); err != nil {
			t.Fatal(err)
		}
		if err := s.calendar(); err != nil {
			t.Fatal(err)
		}
		return count(client)
	}
	const whoDoNotDecide = 2
	examinedFromTheList := len(demoPatients) - 1
	now := time.Now()
	first := seed(now)
	if again := seed(now); first != again || first[1] != len(demoPatients)+whoDoNotDecide || first[2] != 14*len(demoShifts) || first[4] != examinedFromTheList+whoDoNotDecide || first[5] != 6 {
		t.Fatalf("seeded %v, then %v", first, again)
	}
	later := seed(now.AddDate(0, 0, 7))
	if later[0] != first[0] || later[1] != first[1] || later[2] != first[2]+7*len(demoShifts) || later[3] <= first[3] {
		t.Fatalf("a week later %v, before %v", later, first)
	}
}

func TestEverySampleExaminationAnswersTheExercisesQuestions(t *testing.T) {
	client, _ := dbtest.New(t)
	ctx := context.Background()
	s := &seeder{ctx: ctx, db: client, now: time.Now(), password: "hash"}
	if err := s.people(); err != nil {
		t.Fatal(err)
	}

	for _, examination := range client.ClinicalRecord.Query().AllX(ctx) {
		fits, err := exercises.Fits{}.For(ctx, client, examination.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(fits) != client.Technique.Query().CountX(ctx) {
			t.Errorf("%d exercises are approved", len(fits))
		}
		for _, fit := range fits {
			if fit.Group == care.FitMissingData {
				t.Errorf("a sample patient is missing data: %v", fit.Reasons)
			}
		}
		draftedFromIt := roadmapitem.HasRoadmapVersionWith(roadmapversion.ClinicalRecordIDEQ(examination.ID))
		for _, item := range client.RoadmapItem.Query().Where(draftedFromIt).AllX(ctx) {
			if fit := fits[item.TechniqueID]; fit.Group != care.FitSuitable {
				t.Errorf("%s is in a sample roadmap but %s: %v", item.Title, fit.Group, fit.Reasons)
			}
		}
	}
}

func TestSomeSamplePatientsDoNotDecideByThemselves(t *testing.T) {
	client, _ := dbtest.New(t)
	ctx := context.Background()
	s := &seeder{ctx: ctx, db: client, now: time.Now(), password: "hash"}
	if err := s.people(); err != nil {
		t.Fatal(err)
	}

	found := map[care.DecisionMakerKind]int{}
	for _, person := range client.Patient.Query().AllX(ctx) {
		maker, err := patients.DecisionMakers{}.For(ctx, client, person.ID)
		if err != nil {
			t.Fatal(err)
		}
		found[maker.Kind]++
	}

	if found[care.NobodyDecidesYet] != 1 || found[care.ClinicDecides] != 1 || found[care.PatientDecides] != len(demoPatients) {
		t.Errorf("who decides for the sample patients: %v", found)
	}
}

func TestSeedingNeedsADatabaseHere(t *testing.T) {
	here := "postgres://postgres@127.0.0.1:5432/prelude"
	if requireLocal(config.Config{DatabaseURL: here}) != nil {
		t.Fatal("refused a local database")
	}
	if requireLocal(config.Config{DatabaseURL: here, AppEnv: "production"}) == nil ||
		requireLocal(config.Config{DatabaseURL: "postgres://x@db.example.test/prelude"}) == nil {
		t.Fatal("accepted a real database")
	}
}
