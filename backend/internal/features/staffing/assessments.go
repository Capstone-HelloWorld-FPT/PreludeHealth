package staffing

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/therapyorder"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// AssessmentDTO is all that a therapist who only scores the patient learns about them.
type AssessmentDTO struct {
	Order     OrderDTO            `json:"order"`
	Diagnosis *DiagnosisDTO       `json:"diagnosis" doc:"Null until a doctor examined the patient, and in the answer to a new score"`
	Score     *treatment.ScoreDTO `json:"score" doc:"Null until somebody scored the patient for this order"`
	MayScore  bool                `json:"may_score"`
}

type DiagnosisDTO struct {
	Diagnosis    string          `json:"diagnosis"`
	IsStroke     bool            `json:"is_stroke"`
	StrokeType   *string         `json:"stroke_type" enum:"ischemic,hemorrhagic,unknown"`
	AffectedSide *string         `json:"affected_side" enum:"left,right,bilateral"`
	RecordedBy   care.AccountRef `json:"recorded_by"`
	RecordedAt   time.Time       `json:"recorded_at"`
}

type assessmentBody struct {
	Assessment AssessmentDTO `json:"assessment"`
}

// scorers may score a patient. A treating therapist without the order is among them only to be told to wait for it.
var scorers = []care.Party{
	{Relation: care.MainDoctor, Permission: rbac.VisitsManage},
	{Relation: care.CoveringDoctor, Permission: rbac.VisitsManage},
	{Relation: care.AssessingTherapist, Permission: rbac.TherapySessionsRecord},
	{Relation: care.Therapist, Permission: rbac.TherapySessionsRecord},
}

func (f *Feature) showAssessment(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[assessmentBody], error) {
	actor, cs, order, err := f.openOrder(ctx, acc, in.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Therapist, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.AssessingTherapist, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll})
	if err != nil {
		return nil, err
	}
	if actor.Is(care.AssessingTherapist) {
		isTheirs, err := isAssignedTo(ctx, f.DB, order, acc.ID)
		if err != nil {
			return nil, err
		}
		if !isTheirs {
			return nil, f.Refuse(ctx, acc, cs.Patient, "therapy_order", order.ID)
		}
	}
	if order.Kind != therapyorder.KindAssessment {
		return nil, errAssessmentNotOrdered()
	}
	if err := f.LogView(ctx, actor, cs, "therapy_order", order.ID); err != nil {
		return nil, err
	}
	assessment, err := f.assessmentOf(ctx, acc, cs, order.ID)
	if err != nil {
		return nil, err
	}
	assessment.Diagnosis, err = f.diagnosisOf(ctx, order.EpisodeID)
	if err != nil {
		return nil, err
	}
	return rest.OK(assessmentBody{*assessment})
}

func (f *Feature) diagnosisOf(ctx context.Context, episodeID uuid.UUID) (*DiagnosisDTO, error) {
	examination, err := care.LatestExamination(ctx, f.DB, episodeID)
	if err != nil || examination == nil {
		return nil, err
	}
	doctor, err := examination.QueryCreator().Only(ctx)
	if err != nil {
		return nil, err
	}
	return &DiagnosisDTO{
		Diagnosis: examination.Diagnosis, IsStroke: examination.IsStroke,
		StrokeType: (*string)(examination.StrokeType), AffectedSide: (*string)(examination.AffectedSide),
		RecordedBy: care.ToAccountRef(doctor), RecordedAt: examination.RecordedAt,
	}, nil
}

// assessmentOf leaves the diagnosis out: it also answers a therapist whose access ended with the score.
func (f *Feature) assessmentOf(ctx context.Context, acc *ent.Account, cs *care.Case, orderID uuid.UUID) (*AssessmentDTO, error) {
	order, err := withOrderPatient(f.DB.TherapyOrder.Query().Where(therapyorder.IDEQ(orderID))).Only(ctx)
	if err != nil {
		return nil, err
	}
	orders, err := f.toOrderDTOs(ctx, acc, []*ent.TherapyOrder{order})
	if err != nil {
		return nil, err
	}
	out := &AssessmentDTO{Order: orders[0]}

	score, err := f.DB.StageAssessment.Query().Where(stageassessment.OrderIDEQ(orderID), stageassessment.BarthelNotNil()).
		Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).WithCreator().First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if score != nil {
		dto, err := treatment.ToScoreDTO(ctx, f.Titles(), score)
		if err != nil {
			return nil, err
		}
		out.Score = &dto
	}

	_, refusal := f.findScorer(ctx, acc, cs, order)
	out.MayScore = refusal == nil && cs.RequireActive() == nil
	if refusal != nil && !isRefusal(refusal) {
		return nil, refusal
	}
	return out, nil
}

// isRefusal tells a rule that says no from a failure.
func isRefusal(err error) bool {
	_, isRuleBroken := errors.AsType[*rest.Refusal](err)
	return isRuleBroken || errors.Is(err, rbac.ErrForbidden)
}

func errAssessmentNotOrdered() error {
	return rest.Refuse("assessment_not_ordered", "Chờ bác sĩ chẩn đoán và chỉ định.")
}

func isAssignedTo(ctx context.Context, db *ent.Client, order *ent.TherapyOrder, therapistID int64) (bool, error) {
	responsible, err := care.OpenAssignment(ctx, db, order)
	return responsible != nil && *responsible.TherapistID == therapistID, err
}

// findScorer returns whom the account scores the patient as. A super admin only looks: a score is a clinical finding.
func (f *Feature) findScorer(ctx context.Context, acc *ent.Account, cs *care.Case, order *ent.TherapyOrder) (care.Actor, error) {
	actor, isScorer, err := f.Find(ctx, acc, cs.Patient, scorers...)
	if err != nil {
		return care.Actor{}, err
	}
	if !isScorer || actor.IsOutsider {
		return care.Actor{}, rbac.ErrForbidden
	}
	return actor, requireScorable(ctx, f.DB, actor, order)
}

// requireScorable looks at the order before the assignment: its therapist is told that it ended, not that they may not.
func requireScorable(ctx context.Context, db *ent.Client, actor care.Actor, order *ent.TherapyOrder) error {
	examination, err := care.LatestExamination(ctx, db, order.EpisodeID)
	if err != nil {
		return err
	}
	isEnded := order.Status == therapyorder.StatusCompleted || order.Status == therapyorder.StatusCancelled
	switch {
	case order.Kind != therapyorder.KindAssessment || examination == nil:
		return errAssessmentNotOrdered()
	case isEnded:
		return rest.Refuse("wrong_state", "Chỉ định này đã kết thúc.")
	case actor.Is(care.MainDoctor) || actor.Is(care.CoveringDoctor):
		return nil
	case order.Status == therapyorder.StatusWaiting:
		return rest.Refuse("wrong_state", "Chỉ định này chưa được phân công cho kỹ thuật viên.")
	}
	isTheirs, err := isAssignedTo(ctx, db, order, actor.Account.ID)
	if err == nil && !isTheirs {
		err = rbac.ErrForbidden
	}
	return err
}

type ScoreInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		Barthel   int       `json:"barthel" minimum:"0" maximum:"100" multipleOf:"5"`
		FIM       *int      `json:"fim,omitempty" minimum:"18" maximum:"126"`
	}
}

const scoreAction = "assessment.score"

// scoreAssessment stores the score and ends everything the order still held open.
func (f *Feature) scoreAssessment(ctx context.Context, acc *ent.Account, in *ScoreInput) (*rest.Body[assessmentBody], error) {
	order, err := f.DB.TherapyOrder.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, order.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, refusal := f.findScorer(ctx, acc, cs, order)
	if refusal != nil && !isRefusal(refusal) {
		return nil, refusal
	}

	// Storing the score takes the therapist's access away, so a request sent again is answered before it is refused.
	// Looking after the check also covers one that was stored in between.
	scoreID, isRepeated, err := f.Replayed(ctx, acc.ID, in.Body.ClientKey, scoreAction)
	if err != nil {
		return nil, err
	}
	if !isRepeated {
		if errors.Is(refusal, rbac.ErrForbidden) {
			return nil, f.Refuse(ctx, acc, cs.Patient, "therapy_order", order.ID)
		}
		if refusal != nil {
			return nil, refusal
		}
		scoreID, err = f.Once(ctx, acc.ID, in.Body.ClientKey, scoreAction, func(db *ent.Client) (uuid.UUID, error) {
			return f.storeAssessmentScore(ctx, db, actor, cs, in)
		})
		if err != nil {
			return nil, err
		}
	}

	isOfOrder, err := f.DB.StageAssessment.Query().
		Where(stageassessment.IDEQ(scoreID), stageassessment.OrderIDEQ(order.ID)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if !isOfOrder {
		return nil, care.ErrKeyReused()
	}
	assessment, err := f.assessmentOf(ctx, acc, cs, order.ID)
	if err != nil {
		return nil, err
	}
	return rest.OK(assessmentBody{*assessment})
}

func (f *Feature) storeAssessmentScore(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ScoreInput,
) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireActive(); err != nil {
		return uuid.Nil, err
	}
	order, err := db.TherapyOrder.Get(ctx, in.ID.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := requireScorable(ctx, db, actor, order); err != nil {
		return uuid.Nil, err
	}

	score := treatment.Score{Barthel: in.Body.Barthel, FIM: in.Body.FIM}
	scoreID, err := f.Treatment.StoreScore(ctx, db, actor, cs, order.ID, score)
	if err != nil {
		return uuid.Nil, err
	}
	if err := order.Update().SetStatus(therapyorder.StatusCompleted).SetEndedAt(f.Now()).Exec(ctx); err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "therapy_order.completed", "therapy_order", order.ID); err != nil {
		return uuid.Nil, err
	}
	if err := f.Bookings.FinishAssessment(ctx, db, actor, cs, order.ID); err != nil {
		return uuid.Nil, err
	}
	ended, err := f.endUnlessStillNeeded(ctx, db, actor, cs, order, "Đã lưu điểm lượng giá")
	if err != nil {
		return uuid.Nil, err
	}
	return scoreID, f.tellAboutScore(ctx, db, actor, cs, ended)
}

// tellAboutScore tells the main doctor, and the therapist whom a doctor went ahead of.
func (f *Feature) tellAboutScore(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, ended *ent.Assignment) error {
	doctorID, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if doctorID != actor.Account.ID {
		err := f.Tell(ctx, db, care.Notice{
			Type: "assessment.scored", Title: "Đã có điểm lượng giá",
			Body: "Một người bệnh của bạn đã được lượng giá. Mở ứng dụng để xem và khám tiếp.",
		}, doctorID)
		if err != nil {
			return err
		}
	}
	if ended == nil || *ended.TherapistID == actor.Account.ID {
		return nil
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "assessment.ended", Title: "Không cần lượng giá nữa",
		Body: "Bác sĩ đã chấm điểm. Bạn không cần lượng giá người bệnh này.",
	}, *ended.TherapistID)
}
