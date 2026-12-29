package patients

import (
	"context"
	"errors"
	"fmt"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (f *Feature) RemindTurned18(ctx context.Context) error {
	const adultFrom = "%s + interval '18 years'"
	ids, err := f.DB.Patient.Query().Where(patient.CapacityFlaggedAtIsNil(), func(s *sql.Selector) {
		birthday := fmt.Sprintf(adultFrom, s.C(patient.FieldDateOfBirth))
		s.Where(sql.P(func(b *sql.Builder) { b.WriteString(birthday + " <= ").Arg(f.Today()) }))
		s.Where(sql.P(func(b *sql.Builder) {
			b.WriteString(s.C(patient.FieldCreatedAt) + " < " + birthday + " + interval '1 day'")
		}))
	}).IDs(ctx)
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range ids {
		if err := f.InTx(ctx, func(db *ent.Client) error { return f.flagTurned18(ctx, db, id) }); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (f *Feature) flagTurned18(ctx context.Context, db *ent.Client, id uuid.UUID) error {
	cs := &care.Case{Patient: &ent.Patient{ID: id}}
	if err := cs.LockPatient(ctx, db); err != nil {
		return err
	}
	named, err := activeRepresentative(ctx, db, id)
	if err != nil {
		return err
	}
	latest, err := latestAssessment(ctx, db, id)
	if err != nil {
		return err
	}
	maker := decisionMakerOf(cs.Patient, named, latest, f.Today())
	if cs.Patient.CapacityFlaggedAt != nil || !maker.IsCapacityPending {
		return nil
	}
	err = cs.Patient.Update().SetCapacityFlaggedAt(f.Now()).
		SetCapacityFlagSource(patient.CapacityFlagSourceTurned18).Exec(ctx)
	if err != nil {
		return err
	}
	if err := f.SystemEntry(cs, "patient.capacity_flagged", "patient", id).Record(ctx, db); err != nil {
		return err
	}
	news := care.Notice{
		Type: "patient.turned_18", Title: "Người bệnh vừa đủ 18 tuổi",
		Body: "Bác sĩ cần đánh giá khả năng tự quyết ở lần khám tới. Mở ứng dụng để xem.",
	}
	doctor, err := mainDoctorOf(ctx, db, id)
	if err != nil {
		return err
	}
	desk, err := f.HolderIDs(ctx, db, rbac.PatientsUpdate)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, news, append(desk, doctor)...)
}
