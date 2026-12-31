package care

import (
	"context"
	"errors"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
)

// Relation is what an account is to a patient.
type Relation string

const (
	MainDoctor        Relation = "main_doctor"
	CoveringDoctor    Relation = "covering_doctor"
	Therapist         Relation = "therapist"
	CoveringTherapist Relation = "covering_therapist"
	// AssessingTherapist only scores the patient: they don't open the record, train or propose anything.
	AssessingTherapist Relation = "assessing_therapist"
	// Staff treat nobody: the permission alone opens every patient.
	Staff Relation = "staff"
	// Patient looks at their own data.
	Patient Relation = "patient"
	// Decider decides for the patient: the patient, or their representative when they can't.
	Decider   Relation = "decider"
	Caregiver Relation = "caregiver"
)

func (r Relation) isPatientSide() bool { return r == Patient || r == Decider || r == Caregiver }

// Party is who may do something. Those who treat the patient need the relation and the permission, and lose access with
// either one.
type Party struct {
	Relation   Relation
	Permission rbac.Permission
	// Group is what the patient must have opened to the caregiver.
	Group Group
}

// Actor is what the account acts as in one request.
type Actor struct {
	Account *ent.Account
	Party   Party
	// IsOutsider is true for whoever sees the record without treating the patient. Each view of theirs is logged.
	IsOutsider bool
	// role is the name the log keeps.
	role string
}

func (a Actor) IsPatientSide() bool { return a.Party.Relation.isPatientSide() }

func (a Actor) Is(r Relation) bool { return a.Party.Relation == r }

// Find returns the first of the allowed parties that the account is to this patient. Super admins may do what any
// party on the clinic's side may, without treating the patient.
func (c *Clinic) Find(ctx context.Context, acc *ent.Account, patient *ent.Patient, allowed ...Party) (Actor, bool, error) {
	// Nobody uses their staff rights on their own record.
	isOwn := patient.AccountID != nil && *patient.AccountID == acc.ID
	var relations []Relation
	if !isOwn {
		var err error
		if relations, err = c.relations(ctx, acc.ID, patient.ID); err != nil {
			return Actor{}, false, err
		}
	}

	if !isOwn && c.Checker.IsSuperAdmin(acc) {
		// One who really treats the patient acts as that.
		for _, party := range allowed {
			if slices.Contains(relations, party.Relation) {
				return Actor{Account: acc, Party: party, role: string(party.Relation)}, true, nil
			}
		}
		for _, party := range allowed {
			if !party.Relation.isPatientSide() {
				return Actor{Account: acc, Party: party, IsOutsider: true, role: "super_admin"}, true, nil
			}
		}
	}

	for _, party := range allowed {
		actor := Actor{Account: acc, Party: party, role: string(party.Relation)}
		var is bool
		var err error
		switch party.Relation {
		case Staff:
			actor.IsOutsider = true
			if !isOwn {
				is, err = c.Checker.Can(ctx, acc, party.Permission, rbac.Global())
			}
		case Patient:
			if isOwn {
				is, err = c.Consents.UsesApp(ctx, c.DB, patient.ID)
			}
		case Decider:
			var id int64
			id, actor.role, err = c.decider(ctx, c.DB, patient)
			if err == nil && id == acc.ID {
				is, err = c.Consents.UsesApp(ctx, c.DB, patient.ID)
			}
		case Caregiver:
			var caregivers []int64
			caregivers, err = c.Caregivers.WhoMaySee(ctx, c.DB, patient.ID, party.Group)
			is = slices.Contains(caregivers, acc.ID)
		default:
			if slices.Contains(relations, party.Relation) {
				is, err = c.Checker.Can(ctx, acc, party.Permission, rbac.Global())
			}
		}
		if err != nil {
			return Actor{}, false, err
		}
		if is {
			return actor, true, nil
		}
	}
	return Actor{}, false, nil
}

// PatientOf is the caller as a patient, or else the patient they represent. It says nothing about what they may see.
func (c *Clinic) PatientOf(ctx context.Context, accountID int64) (*ent.Patient, error) {
	person, err := c.DB.Patient.Query().Where(patient.AccountIDEQ(accountID)).Only(ctx)
	if !ent.IsNotFound(err) {
		return person, err
	}
	deciding, err := c.DB.Representative.Query().
		Where(representative.AccountIDEQ(accountID), representative.EndedAtIsNil()).
		Order(ent.Desc(representative.FieldID)).WithPatient().First(ctx)
	if err != nil {
		return nil, err
	}
	return deciding.Edges.Patient, nil
}

// Require is Find that refuses and logs the attempt. Call it before opening a transaction, or the refusal undoes the
// entry.
func (c *Clinic) Require(
	ctx context.Context, acc *ent.Account, patient *ent.Patient, entity string, id uuid.UUID, allowed ...Party,
) (Actor, error) {
	actor, ok, err := c.Find(ctx, acc, patient, allowed...)
	if err != nil || ok {
		return actor, err
	}
	return Actor{}, c.Refuse(ctx, acc, patient, entity, id)
}

func (c *Clinic) RequireAuthor(
	ctx context.Context, acc *ent.Account, patient *ent.Patient, entity string, id uuid.UUID, createdBy int64, as Party,
) (Actor, error) {
	if createdBy != acc.ID {
		return Actor{}, c.Refuse(ctx, acc, patient, entity, id)
	}
	mayStill, err := c.Checker.Can(ctx, acc, as.Permission, rbac.Global())
	if err != nil {
		return Actor{}, err
	}
	if !mayStill {
		return Actor{}, c.Refuse(ctx, acc, patient, entity, id)
	}
	return Actor{Account: acc, Party: as, role: string(as.Relation)}, nil
}

// Refuse logs the attempt and returns rbac.ErrForbidden.
func (c *Clinic) Refuse(ctx context.Context, acc *ent.Account, patient *ent.Patient, entity string, id uuid.UUID) error {
	entry := c.denied(acc).On(entity, id)
	entry.PatientID = &patient.ID
	if err := entry.Record(ctx, c.DB); err != nil {
		return err
	}
	return rbac.ErrForbidden
}

// Holds says whether the account has any of the permissions everywhere. For lists that aren't about one patient.
func (c *Clinic) Holds(ctx context.Context, acc *ent.Account, anyOf ...rbac.Permission) (bool, error) {
	err := c.Checker.RequireAny(ctx, acc, anyOf...)
	if errors.Is(err, rbac.ErrForbidden) {
		return false, nil
	}
	return err == nil, err
}

// RequirePermission is Holds that refuses and logs the attempt.
func (c *Clinic) RequirePermission(ctx context.Context, acc *ent.Account, anyOf ...rbac.Permission) error {
	ok, err := c.Holds(ctx, acc, anyOf...)
	if err != nil || ok {
		return err
	}
	if err := c.denied(acc).Record(ctx, c.DB); err != nil {
		return err
	}
	return rbac.ErrForbidden
}

func (c *Clinic) denied(acc *ent.Account) audit.Entry {
	entry := audit.By(acc.ID, "access.denied").Denied()
	entry.OccurredAt = c.Now()
	return entry
}

// relations reads who treats the patient at this moment. Never cache it: access ends the moment the relation does.
func (c *Clinic) relations(ctx context.Context, accountID int64, patientID uuid.UUID) ([]Relation, error) {
	var relations []Relation
	ofPatient := treatmentepisode.PatientIDEQ(patientID)
	assignments, err := c.DB.Assignment.Query().Where(
		assignment.HasEpisodeWith(ofPatient), assignment.EndedAtIsNil(),
		assignment.Or(assignment.DoctorIDEQ(accountID), assignment.TherapistIDEQ(accountID)),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range assignments {
		switch {
		case a.DoctorID != nil:
			relations = append(relations, MainDoctor)
		case a.IsAssessmentOnly:
			relations = append(relations, AssessingTherapist)
		default:
			relations = append(relations, Therapist)
		}
	}
	// Covering somebody opens the record only while the patient is there.
	covers, err := c.DB.Visit.Query().Where(
		visit.PatientIDEQ(patientID), visit.CoveringDoctorIDEQ(accountID), visit.StatusEQ(visit.StatusCheckedIn),
	).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if covers {
		relations = append(relations, CoveringDoctor)
	}
	covers, err = c.DB.TherapySession.Query().Where(
		therapysession.HasEpisodeWith(ofPatient), therapysession.CoveringTherapistIDEQ(accountID),
		therapysession.StatusEQ(therapysession.StatusCheckedIn),
	).Exist(ctx)
	if covers {
		relations = append(relations, CoveringTherapist)
	}
	return relations, err
}

// decider is the account of whoever decides for the patient, or 0 if they have none, and their role in the log.
func (c *Clinic) decider(ctx context.Context, db *ent.Client, patient *ent.Patient) (int64, string, error) {
	maker, err := c.DecisionMakers.For(ctx, db, patient.ID)
	if err != nil {
		return 0, "", err
	}
	switch maker.Kind {
	case PatientDecides:
		if patient.AccountID != nil {
			return *patient.AccountID, "patient", nil
		}
	case RepresentativeDecides:
		person, err := db.Representative.Query().
			Where(representative.IDEQ(maker.RepresentativeID), representative.EndedAtIsNil()).Only(ctx)
		if err != nil && !ent.IsNotFound(err) {
			return 0, "", err
		}
		if err == nil && person.AccountID != nil {
			return *person.AccountID, "representative", nil
		}
	}
	return 0, "", nil
}

// NotOwn leaves the account's own record out of a list: nobody uses the clinic's permissions on it.
func NotOwn(accountID int64) predicate.Patient {
	return patient.Or(patient.AccountIDIsNil(), patient.AccountIDNEQ(accountID))
}

// TreatsAsDoctor and TreatsAsTherapist match the open episodes that this account treats.
func TreatsAsDoctor(accountID int64) predicate.TreatmentEpisode {
	return treatmentepisode.HasAssignmentsWith(assignment.DoctorIDEQ(accountID), assignment.EndedAtIsNil())
}

func TreatsAsTherapist(accountID int64) predicate.TreatmentEpisode {
	return treatmentepisode.HasAssignmentsWith(
		assignment.TherapistIDEQ(accountID), assignment.EndedAtIsNil(), assignment.IsAssessmentOnlyEQ(false),
	)
}

// AssessesAsTherapist matches the open episodes that this account only scores.
func AssessesAsTherapist(accountID int64) predicate.TreatmentEpisode {
	return treatmentepisode.HasAssignmentsWith(
		assignment.TherapistIDEQ(accountID), assignment.EndedAtIsNil(), assignment.IsAssessmentOnlyEQ(true),
	)
}

// WorksHere matches the accounts that may do a staff member's work now. Someone whose work is locked may still sign in.
func WorksHere() predicate.Account {
	return account.And(account.StatusEQ(account.StatusActive), account.WorkLockedAtIsNil())
}

// StillWorks says whether this account may do a staff member's work now.
func StillWorks(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	return db.Account.Query().Where(account.IDEQ(accountID), WorksHere()).Exist(ctx)
}

// IsActive says whether the account exists and may sign in.
func IsActive(ctx context.Context, db *ent.Client, accountID int64) (bool, error) {
	return db.Account.Query().Where(account.IDEQ(accountID), account.StatusEQ(account.StatusActive)).Exist(ctx)
}
