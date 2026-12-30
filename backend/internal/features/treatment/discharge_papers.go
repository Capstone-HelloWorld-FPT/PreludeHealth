package treatment

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

func (f *Feature) checkDischargePaper(ctx context.Context, fitness *FitnessInput) error {
	hasPhoto := fitness.DischargePaperFileID != nil
	isDescribed := strings.TrimSpace(fitness.DischargePaperIssuer) != "" && fitness.DischargePaperDate != ""
	if fitness.DischargePaperDate != "" && care.ParseDay(fitness.DischargePaperDate).After(f.Today()) {
		return rest.Invalid("outpatient_fitness.discharge_paper_date", "Ngày này chưa đến.")
	}
	if hasPhoto && !isDescribed {
		return rest.Invalid("outpatient_fitness.discharge_paper_issuer", "Hãy ghi nơi cấp và ngày cấp giấy ra viện.")
	}
	if !fitness.IsFit {
		return nil
	}

	isRequired, err := settings.Allows(ctx, f.DB, "discharge_paper_required")
	if err != nil {
		return err
	}
	switch {
	case isRequired && !isDescribed:
		return rest.Invalid("outpatient_fitness.discharge_paper_issuer", "Phòng khám yêu cầu giấy ra viện: hãy ghi nơi cấp và ngày cấp.")
	case isRequired && !hasPhoto:
		return rest.Invalid("outpatient_fitness.discharge_paper_file_id", "Phòng khám yêu cầu ảnh chụp giấy ra viện.")
	case !isDescribed && strings.TrimSpace(fitness.NoDischargePaperReason) == "":
		return rest.Invalid("outpatient_fitness.no_discharge_paper_reason", "Hãy ghi lý do chưa có giấy ra viện.")
	}
	return nil
}

func (f *Feature) checkDischargePaperFile(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, fileID uuid.UUID,
) error {
	isOfPatient, err := db.ClinicalRecord.Query().Where(
		clinicalrecord.DischargePaperFileIDEQ(fileID),
		clinicalrecord.HasEpisodeWith(treatmentepisode.PatientIDEQ(cs.Patient.ID)),
	).Exist(ctx)
	if err != nil || isOfPatient {
		return err
	}
	isUsable, err := f.Files.IsUsable(ctx, db, fileID, "discharge_paper", actor.Account.ID)
	if err != nil {
		return err
	}
	if !isUsable {
		return rest.Invalid("outpatient_fitness.discharge_paper_file_id", "Không dùng được tệp này. Hãy tải lại ảnh giấy ra viện.")
	}
	return nil
}
