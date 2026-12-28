package care

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
)

// Ports is what treatment needs from parts of the system that aren't built yet. Whoever builds one implements its
// interface and connects it in api.NewClinic. Every method reads through the client it gets, to join a transaction.
type Ports struct {
	Alerts         Alerts
	Caregivers     Caregivers
	Consents       Consents
	DecisionMakers DecisionMakers
	Deadlines      Deadlines
	ExerciseFits   ExerciseFits
	Files          Files
	Shifts         Shifts
}

// Alerts are about symptoms, and lock exercises.
type Alerts interface {
	// IsLocked says whether an alert stops this exercise now.
	IsLocked(ctx context.Context, db *ent.Client, roadmapItemID uuid.UUID) (bool, error)
}

// Group is a part of the record that a patient may open to a caregiver.
type Group string

const (
	ScheduleGroup Group = "schedule"
	RoadmapGroup  Group = "roadmap"
)

type Caregivers interface {
	// WhoMaySee returns the caregivers with an active link that includes the group. Ask on every request: patients
	// expect a change to work at once.
	WhoMaySee(ctx context.Context, db *ent.Client, patientID uuid.UUID, group Group) ([]int64, error)
}

type Consents interface {
	// UsesApp says whether the patient agreed to use the application. No answer is a no, and they are phoned instead.
	UsesApp(ctx context.Context, db *ent.Client, patientID uuid.UUID) (bool, error)
	// UseSigningCode uses up the code sent to the signer's own phone, and returns whether it was right.
	UseSigningCode(ctx context.Context, db *ent.Client, patientID uuid.UUID, code string) (bool, error)
}

type DecisionMakerKind string

const (
	PatientDecides        DecisionMakerKind = "patient"
	RepresentativeDecides DecisionMakerKind = "representative"
	// TemporarySignerDecides: a relative signs until a doctor has assessed whether the patient can decide.
	TemporarySignerDecides DecisionMakerKind = "temporary_signer"
	// ClinicDecides: the patient can't decide and has no representative.
	ClinicDecides DecisionMakerKind = "clinic"
)

type DecisionMaker struct {
	Kind             DecisionMakerKind
	RepresentativeID uuid.UUID
}

type DecisionMakers interface {
	For(ctx context.Context, db *ent.Client, patientID uuid.UUID) (DecisionMaker, error)
}

type Deadlines interface {
	// AfterWorkingDays is the last day of a deadline. The first one counted is the next working day after from.
	AfterWorkingDays(ctx context.Context, db *ent.Client, from time.Time, days int) (time.Time, error)
}

type FitGroup string

const (
	FitSuitable    FitGroup = "suitable"
	FitCaution     FitGroup = "caution"
	FitMissingData FitGroup = "missing_data"
	FitNotYet      FitGroup = "not_yet"
	FitLocked      FitGroup = "locked"
)

type ExerciseFit struct {
	Group FitGroup
	// Reasons say why it isn't simply suitable.
	Reasons []string
}

type ExerciseFits interface {
	// For puts every technique in use in one group, by its ID. Fixed rules decide it, never the AI.
	For(ctx context.Context, db *ent.Client, examinationID uuid.UUID) (map[uuid.UUID]ExerciseFit, error)
}

type Files interface {
	// IsUsable says whether the account uploaded this file as kind and it passed the checks.
	IsUsable(ctx context.Context, db *ent.Client, fileID uuid.UUID, kind string, accountID int64) (bool, error)
}

type Slot struct {
	ShiftID   uuid.UUID
	AccountID int64
	StartsAt  time.Time
	EndsAt    time.Time
	Places    int
}

// Shifts are the clinic's confirmed shifts. A visit or session takes a place in its shift unless it is cancelled, so
// cancelling one frees the place by itself.
type Shifts interface {
	// Hold finds the slot and keeps others from booking it until the transaction ends. It refuses with slot_full or
	// shift_not_confirmed.
	Hold(ctx context.Context, db *ent.Client, shiftID uuid.UUID, startsAt time.Time) (Slot, error)
	IsWorking(ctx context.Context, db *ent.Client, accountID int64, at time.Time) (bool, error)
	// HasShiftInWeek looks from this Monday to the Sunday after it.
	HasShiftInWeek(ctx context.Context, db *ent.Client, accountID int64, monday time.Time) (bool, error)
	// NextFree returns this person's first free slots after now, earliest first.
	NextFree(ctx context.Context, db *ent.Client, accountID int64, now time.Time, limit int) ([]Slot, error)
}
