package treatment

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// isEmergency: a stroke that may be new, or that was less than a day old, belongs in a hospital. Only a later
// examination changes that.
func isEmergency(record *ent.ClinicalRecord) bool {
	if record.IsNewStrokeSuspected {
		return true
	}
	hasOnset := record.IsStroke && record.OnsetAt != nil
	return hasOnset && isFresh(*record.OnsetAt, record.OnsetHourUnknown, record.RecordedAt)
}

func (in *ExamineInput) isEmergency(now time.Time) bool {
	body := &in.Body
	if body.IsNewStrokeSuspected {
		return true
	}
	hasOnset := body.IsStroke && body.OnsetAt != nil
	return hasOnset && isFresh(in.onset(), body.OnsetHourUnknown, now)
}

func (f *Feature) announceEmergency(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, record *ent.ClinicalRecord,
) error {
	if err := f.Log(ctx, db, actor, cs, "examination.emergency_found", "clinical_record", record.ID); err != nil {
		return err
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "examination.emergency", Title: "Khẩn cấp: gọi 113",
		Body: "Một người bệnh của bạn cần chuyển viện ngay. Mở ứng dụng để xem.",
	}, doctor)
}

func (f *Feature) RequireCurrentEmergency(ctx context.Context, db *ent.Client, record *ent.ClinicalRecord) error {
	latest, err := care.LatestExamination(ctx, db, record.EpisodeID)
	if err != nil {
		return err
	}
	if latest.ID != record.ID || !isEmergency(record) {
		return rest.Refuse("wrong_state", "Lần khám này không phải là tình huống khẩn cấp đang diễn ra.")
	}
	return nil
}
