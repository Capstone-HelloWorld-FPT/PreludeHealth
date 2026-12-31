package staffing

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
)

// longStayDays is after how long in hospital the main doctor has to decide what becomes of the treatment.
const longStayDays = 30

// RemindLongStays asks the main doctor once about a patient who has been in hospital too long.
func (f *Feature) RemindLongStays(ctx context.Context) error {
	episodes, err := f.DB.TreatmentEpisode.Query().Where(
		treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted), treatmentepisode.IsLongStayTold(false),
		treatmentepisode.HospitalizedAtLT(f.Now().AddDate(0, 0, -longStayDays)),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, episode := range episodes {
		err := f.InTx(ctx, func(db *ent.Client) error {
			changed, err := db.TreatmentEpisode.Update().
				Where(treatmentepisode.IDEQ(episode.ID), treatmentepisode.IsLongStayTold(false)).SetIsLongStayTold(true).Save(ctx)
			if err != nil || changed == 0 {
				return err
			}
			doctor, err := care.MainDoctorID(ctx, db, episode.ID)
			if err != nil {
				return err
			}
			return f.Tell(ctx, db, care.Notice{
				Type: "episode.long_hospital_stay", Title: "Người bệnh nằm viện quá 30 ngày",
				Body: "Hãy quyết định giữ tiếp hay đóng đợt điều trị.",
			}, doctor)
		})
		if err != nil {
			return err
		}
	}
	return nil
}
