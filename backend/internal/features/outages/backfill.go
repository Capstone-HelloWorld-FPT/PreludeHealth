package outages

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/backfillentry"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// What the reception types in. Everything else is entered by whoever treated the patient at the time.
var administrative = []string{"attendance", "appointment", "call"}

type BackfillEntryDTO struct {
	ID               uuid.UUID  `json:"id"`
	PatientID        uuid.UUID  `json:"patient_id"`
	SheetNumber      int        `json:"sheet_number"`
	Kind             string     `json:"kind"`
	OccurredAt       time.Time  `json:"occurred_at"`
	EnteredAt        time.Time  `json:"entered_at"`
	Label            string     `json:"label" enum:"nhập bù"`
	Content          string     `json:"content"`
	TherapySessionID *uuid.UUID `json:"therapy_session_id"`
	IsConflict       bool       `json:"is_conflict" doc:"The system held something newer; both are kept"`
	Kept             *string    `json:"kept" enum:"paper,system,both"`
}

type backfillEntryBody struct {
	Entry BackfillEntryDTO `json:"entry"`
}

type backfillEntriesBody struct {
	Entries []BackfillEntryDTO `json:"entries" doc:"In the order to check them: what can hurt first"`
}

func toEntry(e *ent.BackfillEntry) BackfillEntryDTO {
	return BackfillEntryDTO{ID: e.ID, PatientID: e.PatientID, SheetNumber: e.SheetNumber, Kind: string(e.Kind), OccurredAt: e.OccurredAt,
		EnteredAt: e.CreatedAt, Label: "nhập bù", Content: e.Content, TherapySessionID: e.TherapySessionID,
		IsConflict: e.IsConflict, Kept: (*string)(e.Kept)}
}

// treatedThen says whether the account treated the patient at that moment, whatever it does now.
func treatedThen(ctx context.Context, db *ent.Client, accountID int64, patientID uuid.UUID, at time.Time) (bool, error) {
	return db.Assignment.Query().Where(
		assignment.Or(assignment.DoctorIDEQ(accountID), assignment.TherapistIDEQ(accountID)),
		assignment.HasEpisodeWith(treatmentepisode.PatientIDEQ(patientID)),
		assignment.StartedAtLTE(at), assignment.Or(assignment.EndedAtIsNil(), assignment.EndedAtGT(at)),
	).Exist(ctx)
}

// mayEnter judges the right by when the thing happened, not by today.
func (f *Feature) mayEnter(ctx context.Context, acc *ent.Account, kind string, patientID uuid.UUID, at time.Time) error {
	if slices.Contains(administrative, kind) {
		return f.RequirePermission(ctx, acc, rbac.AppointmentsManage)
	}
	ok, err := treatedThen(ctx, f.DB, acc.ID, patientID, at)
	if err == nil && !ok {
		err = rbac.ErrForbidden
	}
	return err
}

func (f *Feature) entries(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[backfillEntriesBody], error) {
	if err := f.requireStaff(ctx, acc); err != nil {
		return nil, err
	}
	rows, err := f.DB.BackfillEntry.Query().Where(backfillentry.OutageIDEQ(in.ID)).
		Order(ent.Asc(backfillentry.FieldOccurredAt)).All(ctx)
	if err != nil {
		return nil, err
	}
	mayAll, err := f.Holds(ctx, acc, rbac.OutagesManage)
	if err != nil {
		return nil, err
	}
	out := backfillEntriesBody{Entries: []BackfillEntryDTO{}}
	for _, row := range rows {
		// The head sees all of them; others what they typed, and what concerns patients they treated.
		if !mayAll && row.EnteredBy != acc.ID {
			ok, err := treatedThen(ctx, f.DB, acc.ID, row.PatientID, f.Now())
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		out.Entries = append(out.Entries, toEntry(row))
	}
	// Enum order is the order of urgency.
	order := []backfillentry.Kind{"emergency", "exercise_lock", "hospital", "consent", "caregiver", "intake", "examination",
		"assessment", "attendance", "session", "appointment", "call"}
	slices.SortStableFunc(out.Entries, func(a, b BackfillEntryDTO) int {
		return slices.Index(order, backfillentry.Kind(a.Kind)) - slices.Index(order, backfillentry.Kind(b.Kind))
	})
	if err := audit.By(acc.ID, "outage.entries_viewed").On("outage", in.ID).Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return rest.OK(out)
}

type BackfillEntryInput struct {
	rest.ID
	Body struct {
		PatientID        uuid.UUID `json:"patient_id"`
		SheetNumber      int       `json:"sheet_number" minimum:"1"`
		Kind             string    `json:"kind" enum:"emergency,exercise_lock,hospital,consent,caregiver,intake,examination,assessment,attendance,session,appointment,call"`
		OccurredAt       time.Time `json:"occurred_at"`
		Content          string    `json:"content" minLength:"1" maxLength:"4000"`
		TherapySessionID uuid.UUID `json:"therapy_session_id,omitempty"`
		RoadmapItemID    uuid.UUID `json:"roadmap_item_id,omitempty" doc:"exercise_lock: the exercise the paper locks"`
		HasNewerRecord   bool      `json:"has_newer_record,omitempty" doc:"The record already holds something newer than the paper"`
	}
}

func (f *Feature) enter(ctx context.Context, acc *ent.Account, in *BackfillEntryInput) (*rest.Body[backfillEntryBody], error) {
	body := in.Body
	open, err := f.DB.Outage.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	if err := f.mayEnter(ctx, acc, body.Kind, body.PatientID, body.OccurredAt); err != nil {
		return nil, err
	}
	if open.ClosedAt != nil {
		return nil, rest.Refuse("wrong_state", "Sự cố này đã đóng.")
	}
	if body.OccurredAt.Before(open.StartedAt) || open.EndedAt != nil && body.OccurredAt.After(*open.EndedAt) {
		return nil, rest.Invalid("occurred_at", "Giờ xảy ra phải nằm trong thời gian sự cố.")
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		return nil, rest.Invalid("content", "Hãy ghi nội dung trên tờ giấy.")
	}
	var row *ent.BackfillEntry
	err = f.InTx(ctx, func(db *ent.Client) error {
		if _, err := f.locked(ctx, db, open.ID); err != nil {
			return err
		}
		// Saving again doesn't make a second copy.
		row, err = db.BackfillEntry.Query().
			Where(backfillentry.OutageIDEQ(open.ID), backfillentry.SheetNumberEQ(body.SheetNumber)).Only(ctx)
		if err == nil {
			if row.PatientID == body.PatientID && row.Content == content && row.OccurredAt.Equal(body.OccurredAt) {
				return nil
			}
			return rest.Refuse("sheet_taken", "Tờ số này đã được nhập với nội dung khác.")
		}
		if !ent.IsNotFound(err) {
			return err
		}
		create := db.BackfillEntry.Create().SetOutageID(open.ID).SetPatientID(body.PatientID).SetSheetNumber(body.SheetNumber).
			SetKind(backfillentry.Kind(body.Kind)).SetOccurredAt(body.OccurredAt).SetContent(content).
			SetEnteredBy(acc.ID).SetCreatedAt(f.Now())
		isConflict := body.HasNewerRecord
		if body.TherapySessionID != uuid.Nil {
			session, err := db.TherapySession.Query().Where(therapysession.IDEQ(body.TherapySessionID),
				therapysession.HasEpisodeWith(treatmentepisode.PatientIDEQ(body.PatientID))).Only(ctx)
			if err != nil {
				return err
			}
			isConflict = isConflict || session.Status != therapysession.StatusBooked
			create.SetTherapySessionID(session.ID)
		}
		if body.RoadmapItemID != uuid.Nil && body.Kind == "exercise_lock" {
			if err := f.lockExercise(ctx, db, body.PatientID, body.RoadmapItemID); err != nil {
				return err
			}
			create.SetRoadmapItemID(body.RoadmapItemID)
		}
		if row, err = create.SetIsConflict(isConflict).Save(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "outage.entry_added").On("backfill_entry", row.ID).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(backfillEntryBody{toEntry(row)})
}

// lockExercise keeps the lock when one side has it and the other doesn't. Unlocking waits for a connection.
func (f *Feature) lockExercise(ctx context.Context, db *ent.Client, patientID, itemID uuid.UUID) error {
	isOfPatient, err := db.RoadmapItem.Query().Where(roadmapitem.IDEQ(itemID), roadmapitem.HasRoadmapVersionWith(
		roadmapversion.HasEpisodeWith(treatmentepisode.PatientIDEQ(patientID)))).Exist(ctx)
	if err != nil {
		return err
	}
	if !isOfPatient {
		return rest.Invalid("roadmap_item_id", "Bài tập này không thuộc lộ trình của người bệnh.")
	}
	isLocked, err := db.ExerciseLock.Query().Where(exerciselock.PatientIDEQ(patientID), exerciselock.RoadmapItemIDEQ(itemID),
		exerciselock.UnlockedAtIsNil(), exerciselock.IsHomeOnlyEQ(false)).Exist(ctx)
	if err != nil || isLocked {
		return err
	}
	return db.ExerciseLock.Create().SetPatientID(patientID).SetRoadmapItemID(itemID).SetReason(exerciselock.ReasonAlert).
		SetLockedAt(f.Now()).Exec(ctx)
}

type BackfillChoiceInput struct {
	rest.ID
	Body struct {
		Kept string `json:"kept" enum:"paper,system,both"`
	}
}

// choose is the main doctor's. Both versions stay whatever they pick.
func (f *Feature) choose(ctx context.Context, acc *ent.Account, in *BackfillChoiceInput) (*rest.Body[backfillEntryBody], error) {
	entry, err := f.DB.BackfillEntry.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	isMain, err := f.DB.Assignment.Query().Where(assignment.DoctorIDEQ(acc.ID), assignment.EndedAtIsNil(),
		assignment.HasEpisodeWith(treatmentepisode.PatientIDEQ(entry.PatientID))).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !isMain {
		return nil, rbac.ErrForbidden
	}
	if !entry.IsConflict {
		return nil, rest.Refuse("wrong_state", "Mục này không xung đột với bản nào.")
	}
	if entry.Kept != nil && string(*entry.Kept) == in.Body.Kept {
		return rest.OK(backfillEntryBody{toEntry(entry)})
	}
	row, err := entry.Update().SetKept(backfillentry.Kept(in.Body.Kept)).SetChosenBy(acc.ID).Save(ctx)
	if err != nil {
		return nil, err
	}
	if err := audit.By(acc.ID, "outage.version_chosen").On("backfill_entry", row.ID).Record(ctx, f.DB); err != nil {
		return nil, err
	}
	return rest.OK(backfillEntryBody{toEntry(row)})
}
