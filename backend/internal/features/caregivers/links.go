package caregivers

import (
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/caregiverlink"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/internal/platform/care"
)

// Links is care.Caregivers on what patients approved. It asks on every request, so a change works at once.
type Links struct {
	Clinic *care.Clinic
}

// running matches the approved links that are still in date.
func (l Links) running() predicate.CaregiverLink {
	return caregiverlink.And(
		caregiverlink.StatusEQ(caregiverlink.StatusActive),
		caregiverlink.Or(caregiverlink.EndsOnIsNil(), caregiverlink.EndsOnGTE(l.Clinic.Today())),
	)
}

// isSharing is false when the patient didn't agree to share, and when nobody can say.
func (l Links) isSharing(ctx context.Context, db *ent.Client, patientID uuid.UUID) bool {
	agreed, err := l.Clinic.Consents.Agrees(ctx, db, patientID, care.SharingPurpose)
	if err != nil {
		slog.WarnContext(ctx, "nobody could say whether the patient agreed to share", "err", err)
		return false
	}
	return agreed
}

func (l Links) WhoMaySee(ctx context.Context, db *ent.Client, patientID uuid.UUID, group care.Group) ([]int64, error) {
	rows, err := db.CaregiverLink.Query().Where(l.running(), caregiverlink.PatientIDEQ(patientID)).All(ctx)
	if err != nil || len(rows) == 0 || !l.isSharing(ctx, db, patientID) {
		return nil, err
	}
	var ids []int64
	for _, row := range rows {
		if slices.Contains(row.Groups, string(group)) {
			ids = append(ids, *row.CaregiverID)
		}
	}
	return ids, nil
}

func (l Links) LinksOf(ctx context.Context, db *ent.Client, accountID int64) ([]care.CaregiverLink, error) {
	rows, err := db.CaregiverLink.Query().Where(l.running(), caregiverlink.CaregiverIDEQ(accountID)).
		Order(ent.Asc(caregiverlink.FieldCreatedAt, caregiverlink.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	held := make([]care.CaregiverLink, 0, len(rows))
	for _, row := range rows {
		link := care.CaregiverLink{PatientID: row.PatientID}
		if l.isSharing(ctx, db, row.PatientID) {
			for _, group := range row.Groups {
				link.Groups = append(link.Groups, care.Group(group))
			}
		}
		held = append(held, link)
	}
	return held, nil
}

func (l Links) LinkedTo(ctx context.Context, db *ent.Client, patientID uuid.UUID) ([]int64, error) {
	rows, err := db.CaregiverLink.Query().Where(l.running(), caregiverlink.PatientIDEQ(patientID)).All(ctx)
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = *row.CaregiverID
	}
	return ids, err
}
