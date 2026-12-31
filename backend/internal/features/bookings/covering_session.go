package bookings

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type CoverSessionInput struct {
	rest.ID
	Body struct {
		TherapistID int64 `json:"therapist_id"`
	}
}

// coverSession gives one of today's sessions to another therapist with the same skill who is working now, when the
// responsible one is away or the session is outside their shift. It opens the record to them for this session only.
func (f *Feature) coverSession(ctx context.Context, acc *ent.Account, in *CoverSessionInput) (*rest.Body[sessionBody], error) {
	substitute := in.Body.TherapistID
	return f.changeSession(ctx, acc, in.ID.ID, func(db *ent.Client, actor care.Actor, cs *care.Case, s *ent.TherapySession) error {
		if s.CoveringTherapistID != nil && *s.CoveringTherapistID == substitute {
			return nil
		}
		isOpen := s.Status == therapysession.StatusBooked || s.Status == therapysession.StatusCheckedIn
		if !isOpen || !care.DateOf(s.StartsAt).Equal(f.Today()) {
			return rest.Refuse("wrong_state", "Chỉ xếp người tập thay cho buổi của hôm nay và chưa ghi kết quả.")
		}
		order, err := db.TherapyOrder.Get(ctx, s.OrderID)
		if err != nil {
			return err
		}
		hasSkill, err := db.TherapistSkill.Query().Where(
			therapistskill.TherapistIDEQ(substitute), therapistskill.SkillEQ(therapistskill.Skill(order.Skill)),
		).Exist(ctx)
		if err != nil {
			return err
		}
		if !hasSkill || substitute == s.TherapistID {
			return rest.Invalid("therapist_id", "Hãy chọn một kỹ thuật viên khác có cùng kỹ năng.")
		}
		isWorking, err := f.Shifts.IsWorking(ctx, db, substitute, f.Now())
		if err != nil {
			return err
		}
		if !isWorking {
			return rest.Invalid("therapist_id", "Kỹ thuật viên này không trong ca lúc này.")
		}
		if err := s.Update().SetCoveringTherapistID(substitute).Exec(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "therapy_session.covered", "therapy_session", s.ID); err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "session.covering", Title: "Bạn được xếp tập thay", Body: "Mở ứng dụng để xem buổi tập hôm nay.",
		}, substitute)
	}, reception)
}
