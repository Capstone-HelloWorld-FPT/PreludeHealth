package staffing

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/absencereview"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type AbsenceReviewDTO struct {
	ID           uuid.UUID `json:"id"`
	Direction    string    `json:"direction" enum:"contact_more,tell_head"`
	Reason       string    `json:"reason"`
	ContactBy    *string   `json:"contact_by" format:"date"`
	IsHeadAgreed *bool     `json:"is_head_agreed" doc:"Null until the head answers a tell_head"`
	HeadNote     *string   `json:"head_note"`
	CreatedAt    time.Time `json:"created_at"`
}

type absenceReviewBody struct {
	Review AbsenceReviewDTO `json:"review"`
}

type absenceReviewsBody struct {
	Reviews []AbsenceReviewDTO `json:"reviews" doc:"Newest first"`
}

func toAbsenceReviewDTO(r *ent.AbsenceReview) AbsenceReviewDTO {
	return AbsenceReviewDTO{
		ID: r.ID, Direction: string(r.Direction), Reason: r.Reason, ContactBy: care.Day(r.ContactBy),
		IsHeadAgreed: r.IsHeadAgreed, HeadNote: r.HeadNote, CreatedAt: r.CreatedAt,
	}
}

type AbsenceReviewInput struct {
	rest.ID
	Body struct {
		Direction string `json:"direction" enum:"contact_more,tell_head" doc:"To start closing, end the treatment for lost_contact instead"`
		Reason    string `json:"reason" minLength:"1" maxLength:"2000" pattern:"\\S"`
		ContactBy string `json:"contact_by,omitempty" format:"date" doc:"contact_more: the new deadline to reach the patient"`
	}
}

func (f *Feature) reviewAbsence(ctx context.Context, acc *ent.Account, in *AbsenceReviewInput) (*rest.Body[absenceReviewBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer)
	if err != nil {
		return nil, err
	}
	direction := absencereview.Direction(in.Body.Direction)
	var contactBy time.Time
	if direction == absencereview.DirectionContactMore {
		if in.Body.ContactBy == "" || care.ParseDay(in.Body.ContactBy).Before(f.Today()) {
			return nil, rest.Invalid("contact_by", "Chọn hạn liên lạc mới, từ hôm nay trở đi.")
		}
		contactBy = care.ParseDay(in.Body.ContactBy)
	}
	var stored *ent.AbsenceReview
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		create := db.AbsenceReview.Create().SetEpisodeID(cs.Episode.ID).SetDirection(direction).
			SetReason(strings.TrimSpace(in.Body.Reason)).SetCreatedBy(acc.ID).SetCreatedAt(f.Now())
		if !contactBy.IsZero() {
			create.SetContactBy(contactBy)
		}
		var err error
		if stored, err = create.Save(ctx); err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "absence.reviewed", "absence_review", stored.ID); err != nil {
			return err
		}
		if direction == absencereview.DirectionContactMore {
			return f.callAgain(ctx, db, cs)
		}
		return f.TellHolders(ctx, db, care.Notice{
			Type: "absence.head_asked", Title: "Người bệnh vắng cần Trưởng khoa xem",
			Body: "Bác sĩ chính nhờ bạn xem một người bệnh đã ngừng đến. Mở ứng dụng để xem.",
		}, rbac.ClosuresDecide)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(absenceReviewBody{toAbsenceReviewDTO(stored)})
}

// callAgain keeps one open call for the reception.
func (f *Feature) callAgain(ctx context.Context, db *ent.Client, cs *care.Case) error {
	isWaiting, err := db.CallTask.Query().
		Where(calltask.PatientIDEQ(cs.Patient.ID), calltask.KindEQ(calltask.KindRebook), calltask.DoneAtIsNil()).Exist(ctx)
	if err != nil || isWaiting {
		return err
	}
	return f.AskToCall(ctx, db, cs.Patient.ID, calltask.KindRebook, care.About{EpisodeID: cs.Episode.ID})
}

type HeadAnswerInput struct {
	rest.ID
	Body struct {
		IsAgreed  bool   `json:"is_agreed" doc:"Agrees that the treatment may start closing"`
		Note      string `json:"note" minLength:"1" maxLength:"2000" pattern:"\\S"`
		ContactBy string `json:"contact_by,omitempty" format:"date" doc:"When not agreed: the new deadline to reach the patient"`
	}
}

func (f *Feature) answerAbsenceReview(ctx context.Context, acc *ent.Account, in *HeadAnswerInput) (*rest.Body[absenceReviewBody], error) {
	review, err := f.DB.AbsenceReview.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, review.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "absence_review", review.ID, closureJudge)
	if err != nil {
		return nil, err
	}
	if !in.Body.IsAgreed && (in.Body.ContactBy == "" || care.ParseDay(in.Body.ContactBy).Before(f.Today())) {
		return nil, rest.Invalid("contact_by", "Chưa đồng ý thì ghi hạn liên lạc mới.")
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		update := db.AbsenceReview.Update().Where(
			absencereview.IDEQ(review.ID), absencereview.DirectionEQ(absencereview.DirectionTellHead), absencereview.HeadAtIsNil(),
		).SetIsHeadAgreed(in.Body.IsAgreed).SetHeadNote(strings.TrimSpace(in.Body.Note)).SetHeadBy(acc.ID).SetHeadAt(f.Now())
		if !in.Body.IsAgreed {
			update.SetContactBy(care.ParseDay(in.Body.ContactBy))
		}
		changed, err := update.Save(ctx)
		if err != nil {
			return err
		}
		if changed == 0 {
			return rest.Refuse("wrong_state", "Yêu cầu này không còn chờ trả lời.")
		}
		if err := f.Log(ctx, db, actor, cs, "absence.head_answered", "absence_review", review.ID); err != nil {
			return err
		}
		if !in.Body.IsAgreed {
			if err := f.callAgain(ctx, db, cs); err != nil {
				return err
			}
		}
		doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		return f.Tell(ctx, db, care.Notice{
			Type: "absence.head_answered", Title: "Trưởng khoa đã trả lời", Body: "Mở ứng dụng để xem.",
		}, doctor)
	})
	if err != nil {
		return nil, err
	}
	if review, err = f.DB.AbsenceReview.Get(ctx, review.ID); err != nil {
		return nil, err
	}
	return rest.OK(absenceReviewBody{toAbsenceReviewDTO(review)})
}

func (f *Feature) listAbsenceReviews(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[absenceReviewsBody], error) {
	cs, err := f.Case(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "episode", cs.Episode.ID, closer, closureJudge)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", cs.Episode.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.AbsenceReview.Query().Where(absencereview.EpisodeIDEQ(cs.Episode.ID)).
		Order(ent.Desc(absencereview.FieldCreatedAt, absencereview.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]AbsenceReviewDTO, len(rows))
	for i, row := range rows {
		out[i] = toAbsenceReviewDTO(row)
	}
	return rest.OK(absenceReviewsBody{out})
}

// requireHeadFirst has the head look before a vulnerable patient's treatment starts closing: somebody who can't decide
// for themselves, or whom the main doctor asked the head about.
func (f *Feature) requireHeadFirst(ctx context.Context, db *ent.Client, cs *care.Case) error {
	maker, err := f.DecisionMakers.For(ctx, db, cs.Patient.ID)
	if err != nil {
		return err
	}
	last, err := db.AbsenceReview.Query().Where(
		absencereview.EpisodeIDEQ(cs.Episode.ID), absencereview.DirectionEQ(absencereview.DirectionTellHead),
	).Order(ent.Desc(absencereview.FieldCreatedAt, absencereview.FieldID)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	isVulnerable := last != nil || cs.Patient.CapacityFlaggedAt != nil ||
		maker.Kind != care.PatientDecides && maker.Kind != care.RepresentativeDecides
	if !isVulnerable || last != nil && last.IsHeadAgreed != nil && *last.IsHeadAgreed {
		return nil
	}
	return rest.Refuse("head_first", "Người bệnh dễ tổn thương. Hãy báo Trưởng khoa xem trước khi chờ đóng.")
}
