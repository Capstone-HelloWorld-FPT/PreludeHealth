package care

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
)

// Ports is what treatment needs from parts of the system that aren't built yet. Whoever builds one implements its
// interface and connects it in api.NewClinic. Every method reads through the client it gets, to join a transaction.
type Ports struct {
	Caregivers     Caregivers
	Consents       Consents
	DaysOff        DaysOff
	DecisionMakers DecisionMakers
	ExerciseFits   ExerciseFits
	Files          Files
	Shifts         Shifts
	Suggester      Suggester
}

// Group is a part of the record that a patient may open to a caregiver.
type Group string

const (
	ScheduleGroup Group = "schedule"
	RoadmapGroup  Group = "roadmap"
	ProgressGroup Group = "progress"
	RecordGroup   Group = "record"
	AskAIGroup    Group = "ask_ai"
)

type CaregiverLink struct {
	PatientID uuid.UUID
	Groups    []Group
}

func (l CaregiverLink) Opens(group Group) bool { return slices.Contains(l.Groups, group) }

type Caregivers interface {
	// WhoMaySee returns the caregivers with an active link that includes the group. Ask on every request: patients
	// expect a change to work at once.
	WhoMaySee(ctx context.Context, db *ent.Client, patientID uuid.UUID, group Group) ([]int64, error)
	LinksOf(ctx context.Context, db *ent.Client, accountID int64) ([]CaregiverLink, error)
	LinkedTo(ctx context.Context, db *ent.Client, patientID uuid.UUID) ([]int64, error)
}

type Consents interface {
	// UsesApp says whether the patient agreed to use the application. No answer is a no, and they are phoned instead.
	UsesApp(ctx context.Context, db *ent.Client, patientID uuid.UUID) (bool, error)
	// SendSigningCode emails a code to whoever decides for the patient now. It refuses when they have no verified email.
	SendSigningCode(ctx context.Context, db *ent.Client, patientID uuid.UUID, signing Signing) error
	// UseSigningCode uses up the code that was emailed for exactly this, and returns whether it was right.
	UseSigningCode(ctx context.Context, db *ent.Client, patientID uuid.UUID, signing Signing, code string) (bool, error)
	Agrees(ctx context.Context, db *ent.Client, patientID uuid.UUID, purpose Purpose) (bool, error)
}

// Signing is what a code signs. A code for one decision about one roadmap version signs nothing else.
type Signing struct {
	RoadmapVersionID uuid.UUID
	Decision         string
}

type Purpose string

const (
	UseAppPurpose        Purpose = "app"
	ChatPurpose          Purpose = "chat"
	SharingPurpose       Purpose = "sharing"
	AISuggestionsPurpose Purpose = "ai_suggestions"
	VideoPurpose         Purpose = "video"
)

type DecisionMakerKind string

const (
	PatientDecides        DecisionMakerKind = "patient"
	RepresentativeDecides DecisionMakerKind = "representative"
	// TemporarySignerDecides: a relative signs until a doctor has assessed whether the patient can decide.
	TemporarySignerDecides DecisionMakerKind = "temporary_signer"
	// ClinicDecides: the patient can't decide and has no representative.
	ClinicDecides    DecisionMakerKind = "clinic"
	NobodyDecidesYet DecisionMakerKind = "nobody"
)

type DecisionMaker struct {
	Kind              DecisionMakerKind
	RepresentativeID  uuid.UUID
	IsCapacityPending bool
	MayConsentToData  bool
}

type DecisionMakers interface {
	For(ctx context.Context, db *ent.Client, patientID uuid.UUID) (DecisionMaker, error)
}

type FitGroup string

const (
	FitSuitable    FitGroup = "suitable"
	FitCaution     FitGroup = "caution"
	FitMissingData FitGroup = "missing_data"
	FitNotYet      FitGroup = "not_yet"
	FitLocked      FitGroup = "locked"
)

type CauseKind string

const (
	CauseLock    CauseKind = "lock"
	CauseNotYet  CauseKind = "not_yet"
	CauseMissing CauseKind = "missing"
	CauseCaution CauseKind = "caution"
)

const UnknownValue = "unknown"

type FitCause struct {
	Kind       CauseKind
	Reason     string
	FactorCode string
	BodyRegion string
	Value      string
	Grade      *int
}

type ExerciseFit struct {
	Group FitGroup
	// Reasons say why it isn't simply suitable: those of the causes that decided the group.
	Reasons        []string
	Causes         []FitCause
	Regions        map[string]ExerciseFit
	NotStated      []string
	NeedsSelfCheck bool
	After          []uuid.UUID
}

func (fit ExerciseFit) In(region string) ExerciseFit {
	if at, isDoneThere := fit.Regions[region]; isDoneThere {
		return at
	}
	return fit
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
	// HoldCover checks the covering clinician's shift and keeps it open until the transaction ends.
	HoldCover(ctx context.Context, db *ent.Client, accountID int64, at time.Time) (bool, error)
	IsWorking(ctx context.Context, db *ent.Client, accountID int64, at time.Time) (bool, error)
	// HasShiftInWeek looks from this Monday to the Sunday after it.
	HasShiftInWeek(ctx context.Context, db *ent.Client, accountID int64, monday time.Time) (bool, error)
	// NextFree returns this person's first free slots after now, earliest first.
	NextFree(ctx context.Context, db *ent.Client, accountID int64, now time.Time, limit int) ([]Slot, error)
}

type DeadlineKind string

const (
	LegalDeadline  DeadlineKind = "legal"
	ClinicDeadline DeadlineKind = "clinic"
)

type DaysOff interface {
	Between(ctx context.Context, db *ent.Client, kind DeadlineKind, from, to time.Time) ([]time.Time, error)
}
