package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/examinationview"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) markUnseen(ctx context.Context, accountID int64, records []*ent.ClinicalRecord, out []ExaminationDTO) error {
	ids := make([]uuid.UUID, len(records))
	for i, record := range records {
		ids[i] = record.ID
	}
	views, err := f.DB.ExaminationView.Query().
		Where(examinationview.AccountIDEQ(accountID), examinationview.ClinicalRecordIDIn(ids...)).All(ctx)
	if err != nil {
		return err
	}
	seen := map[uuid.UUID]bool{}
	for _, view := range views {
		seen[view.ClinicalRecordID] = true
	}
	for i, record := range records {
		out[i].IsUnseen = record.IsViewTracked && !seen[record.ID]
	}
	return nil
}

func (f *Feature) seeExamination(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	record, err := f.DB.ClinicalRecord.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	if _, _, err := f.openEpisode(ctx, acc, record.EpisodeID, viewers...); err != nil {
		return nil, err
	}
	err = f.DB.ExaminationView.Create().SetAccountID(acc.ID).SetClinicalRecordID(record.ID).SetCreatedAt(f.Now()).Exec(ctx)
	if ent.IsConstraintError(err) {
		err = nil
	}
	return nil, err
}
