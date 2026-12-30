package treatment

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ScoreDTO struct {
	ID         uuid.UUID       `json:"id"`
	Barthel    int             `json:"barthel"`
	FIM        *int            `json:"fim"`
	OrderID    *uuid.UUID      `json:"order_id" doc:"Null for a score from an examination"`
	RecordedBy care.AccountRef `json:"recorded_by"`
	RecordedAt time.Time       `json:"recorded_at"`

	RecordedByTitle *care.Title `json:"recorded_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
}

var (
	asDoctor    = care.TitleRule{Permission: rbac.VisitsManage, Title: care.TitleDoctor}
	asTherapist = care.TitleRule{Permission: rbac.TherapySessionsRecord, Title: care.TitleTherapist}
)

// ToScoreDTO needs the score's creator loaded.
func ToScoreDTO(ctx context.Context, titles *care.Titles, score *ent.StageAssessment) (ScoreDTO, error) {
	rules := []care.TitleRule{asDoctor, asTherapist}
	if score.OrderID != nil {
		rules = []care.TitleRule{asTherapist, asDoctor}
	}
	title, err := titles.Of(ctx, &score.Edges.Creator.ID, rules...)
	return ScoreDTO{
		ID: score.ID, Barthel: *score.Barthel, FIM: score.Fim, OrderID: score.OrderID,
		RecordedBy: care.ToAccountRef(score.Edges.Creator), RecordedByTitle: title, RecordedAt: score.RecordedAt,
	}, err
}

type scoresBody struct {
	Scores []ScoreDTO `json:"scores" doc:"Newest first, from assessment orders and from examinations"`
}

func (f *Feature) listScores(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[scoresBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, viewers...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	rows, err := scoresOf(f.DB, in.ID).WithCreator().All(ctx)
	if err != nil {
		return nil, err
	}
	titles := f.Titles()
	scores := make([]ScoreDTO, len(rows))
	for i, row := range rows {
		if scores[i], err = ToScoreDTO(ctx, titles, row); err != nil {
			return nil, err
		}
	}
	return rest.OK(scoresBody{scores})
}

// scoresOf are the assessments with a Barthel score, newest first.
func scoresOf(db *ent.Client, episodeID uuid.UUID) *ent.StageAssessmentQuery {
	return db.StageAssessment.Query().
		Where(stageassessment.EpisodeIDEQ(episodeID), stageassessment.BarthelNotNil()).
		Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID))
}

type Score struct {
	Barthel int
	FIM     *int
}

// StoreScore keeps what was measured for an assessment order, and checks the roadmap against it. It isn't tied to an
// examination: the scores and the stage found there stay as they were.
func (f *Feature) StoreScore(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, orderID uuid.UUID, score Score,
) (uuid.UUID, error) {
	previous, err := scoresOf(db, cs.Episode.ID).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return uuid.Nil, err
	}
	stored, err := db.StageAssessment.Create().SetEpisodeID(cs.Episode.ID).SetOrderID(orderID).
		SetBarthel(score.Barthel).SetNillableFim(score.FIM).
		SetCreatedBy(actor.Account.ID).SetRecordedAt(f.Now()).Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "barthel.recorded", "stage_assessment", stored.ID); err != nil {
		return uuid.Nil, err
	}

	if previous == nil || !isScoreChanged(previous, stored) {
		return stored.ID, nil
	}
	return stored.ID, f.recheckScore(ctx, db, cs)
}

func isScoreChanged(previous, latest *ent.StageAssessment) bool {
	hasBothFIM := previous.Fim != nil && latest.Fim != nil
	return *previous.Barthel != *latest.Barthel || hasBothFIM && *previous.Fim != *latest.Fim
}
