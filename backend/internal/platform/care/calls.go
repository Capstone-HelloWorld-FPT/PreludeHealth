package care

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/therapyorder"
)

// About is what a phone call is about: one of them. The patient alone when it is nothing in particular.
type About struct {
	PatientID uuid.UUID
	EpisodeID uuid.UUID
	VisitID   uuid.UUID
	SessionID uuid.UUID
}

func (a About) open() []predicate.CallTask {
	isOpen := []predicate.CallTask{calltask.DoneAtIsNil()}
	switch {
	case a.VisitID != uuid.Nil:
		return append(isOpen, calltask.VisitIDEQ(a.VisitID))
	case a.SessionID != uuid.Nil:
		return append(isOpen, calltask.TherapySessionIDEQ(a.SessionID))
	case a.EpisodeID != uuid.Nil:
		return append(isOpen, calltask.EpisodeIDEQ(a.EpisodeID))
	default:
		return append(isOpen, calltask.PatientIDEQ(a.PatientID), calltask.VisitIDIsNil(), calltask.TherapySessionIDIsNil(), calltask.EpisodeIDIsNil())
	}
}

// AskToCall has the reception phone the patient, unless the same call is still open: one unique index for each kind of
// About decides that.
func (c *Clinic) AskToCall(ctx context.Context, db *ent.Client, patientID uuid.UUID, kind calltask.Kind, about About) error {
	create := db.CallTask.Create().SetPatientID(patientID).SetKind(kind).SetCreatedAt(c.Now())
	switch {
	case about.VisitID != uuid.Nil:
		create.SetVisitID(about.VisitID)
	case about.SessionID != uuid.Nil:
		create.SetTherapySessionID(about.SessionID)
	case about.EpisodeID != uuid.Nil:
		create.SetEpisodeID(about.EpisodeID)
	}
	// PostgreSQL returns no row for a call that is already open.
	if err := create.OnConflict().DoNothing().Exec(ctx); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	return nil
}

// FinishCalls closes the open calls of these kinds because their reason is gone; every kind when none is named.
func (c *Clinic) FinishCalls(ctx context.Context, db *ent.Client, about About, accountID int64, kinds ...calltask.Kind) error {
	update := db.CallTask.Update().Where(about.open()...).SetDoneAt(c.Now()).SetDoneBy(accountID)
	if len(kinds) > 0 {
		update.Where(calltask.KindIn(kinds...))
	}
	return update.Exec(ctx)
}

// TellOrCall tells the patient's side, and has them phoned when the application doesn't reach them in time.
func (c *Clinic) TellOrCall(
	ctx context.Context, db *ent.Client, patient *ent.Patient, n Notice, isSoon bool, kind calltask.Kind, about About,
) error {
	isTold, err := c.TellPatientSide(ctx, db, patient, ScheduleGroup, n)
	if err != nil || isTold && !isSoon {
		return err
	}
	return c.AskToCall(ctx, db, patient.ID, kind, about)
}

// OpenAssignment is who is responsible for the order's skill now, or nil. Scoring has its own.
func OpenAssignment(ctx context.Context, db *ent.Client, order *ent.TherapyOrder) (*ent.Assignment, error) {
	a, err := db.Assignment.Query().Where(
		assignment.EpisodeIDEQ(order.EpisodeID), assignment.SkillEQ(assignment.Skill(order.Skill)), assignment.EndedAtIsNil(),
		assignment.IsAssessmentOnlyEQ(order.Kind == therapyorder.KindAssessment),
	).Order(ent.Asc(assignment.FieldID)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return a, err
}
