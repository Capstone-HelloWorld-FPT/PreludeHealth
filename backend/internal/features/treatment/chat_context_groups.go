package treatment

import (
	"context"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciseresult"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/care"
)

const progressDays = 14

type ChatAppointmentDTO struct {
	StartsAt time.Time `json:"starts_at"`
	Kind     string    `json:"kind" enum:"first_visit,follow_up,review,therapy,assessment"`
}

type ChatScheduleDTO struct {
	Upcoming []ChatAppointmentDTO `json:"upcoming"`
}

type ChatExerciseDTO struct {
	Name        string `json:"name"`
	BodyRegion  string `json:"body_region"`
	IsAtHome    bool   `json:"is_at_home"`
	DaysPerWeek int    `json:"days_per_week"`
	TimesPerDay *int   `json:"times_per_day"`
	IsLocked    bool   `json:"is_locked"`
}

type ChatRoadmapDTO struct {
	IsPaused  bool              `json:"is_paused"`
	Exercises []ChatExerciseDTO `json:"exercises"`
}

type ChatProgressDTO struct {
	Barthel               *int `json:"barthel"`
	FIM                   *int `json:"fim"`
	ScoredDaysAgo         *int `json:"scored_days_ago"`
	ExercisesDoneIn14Days int  `json:"exercises_done_in_14_days"`
}

type ChatFindingDTO struct {
	FactorCode string  `json:"factor_code"`
	Answer     string  `json:"answer"`
	BodyRegion *string `json:"body_region"`
	Grade      *int    `json:"grade"`
}

type ChatRecordDTO struct {
	ClinicalStage *string          `json:"clinical_stage"`
	TimeStage     *string          `json:"time_stage"`
	StrokeType    *string          `json:"stroke_type"`
	AffectedSide  *string          `json:"affected_side"`
	Findings      []ChatFindingDTO `json:"findings"`
}

func (f *Feature) sharedGroups(ctx context.Context, cs *care.Case, groups []care.Group) (ChatContextDTO, error) {
	var shared ChatContextDTO
	var err error
	if slices.Contains(groups, care.ScheduleGroup) {
		if shared.Schedule, err = f.sharedSchedule(ctx, cs); err != nil {
			return ChatContextDTO{}, err
		}
	}
	if slices.Contains(groups, care.RoadmapGroup) {
		if shared.Roadmap, err = f.sharedRoadmap(ctx, cs); err != nil {
			return ChatContextDTO{}, err
		}
	}
	if slices.Contains(groups, care.ProgressGroup) {
		if shared.Progress, err = f.sharedProgress(ctx, cs); err != nil {
			return ChatContextDTO{}, err
		}
	}
	if slices.Contains(groups, care.RecordGroup) {
		if shared.Record, err = f.sharedRecord(ctx, cs); err != nil {
			return ChatContextDTO{}, err
		}
	}
	return shared, nil
}

var visitKinds = map[visit.Kind]string{
	visit.KindFirst: "first_visit", visit.KindFollowUp: "follow_up", visit.KindReview: "review",
}

func (f *Feature) sharedSchedule(ctx context.Context, cs *care.Case) (*ChatScheduleDTO, error) {
	upcoming := []ChatAppointmentDTO{}
	visits, err := f.DB.Visit.Query().Where(
		visit.PatientIDEQ(cs.Patient.ID), visit.StatusIn(visit.StatusBooked, visit.StatusCheckedIn),
		visit.StartsAtGTE(f.Now()),
	).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, booked := range visits {
		upcoming = append(upcoming, ChatAppointmentDTO{StartsAt: *booked.StartsAt, Kind: visitKinds[booked.Kind]})
	}

	if cs.Episode != nil {
		sessions, err := f.DB.TherapySession.Query().Where(
			therapysession.EpisodeIDEQ(cs.Episode.ID),
			therapysession.StatusIn(therapysession.StatusBooked, therapysession.StatusCheckedIn),
			therapysession.StartsAtGTE(f.Now()),
		).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, session := range sessions {
			kind := "therapy"
			if session.IsAssessmentOnly {
				kind = "assessment"
			}
			upcoming = append(upcoming, ChatAppointmentDTO{StartsAt: session.StartsAt, Kind: kind})
		}
	}

	slices.SortFunc(upcoming, func(a, b ChatAppointmentDTO) int { return a.StartsAt.Compare(b.StartsAt) })
	return &ChatScheduleDTO{Upcoming: upcoming}, nil
}

func (f *Feature) sharedRoadmap(ctx context.Context, cs *care.Case) (*ChatRoadmapDTO, error) {
	roadmap := &ChatRoadmapDTO{Exercises: []ChatExerciseDTO{}}
	if cs.Episode == nil {
		return roadmap, nil
	}
	version, err := care.ApprovedRoadmap(ctx, f.DB, cs.Episode.ID)
	if err != nil || version == nil {
		return roadmap, err
	}
	items, err := itemsOf(ctx, f.DB, version.ID)
	if err != nil {
		return nil, err
	}
	stopped, err := f.limitsOf(ctx, version, items)
	if err != nil {
		return nil, err
	}

	roadmap.IsPaused = version.PausedAt != nil
	for _, item := range items {
		roadmap.Exercises = append(roadmap.Exercises, ChatExerciseDTO{
			Name: item.Edges.Technique.Name, BodyRegion: item.BodyRegion, IsAtHome: item.IsHome,
			DaysPerWeek: len(item.HomeDays), TimesPerDay: item.HomeTimesPerDay, IsLocked: stopped.locked[item.ID],
		})
	}
	return roadmap, nil
}

func (f *Feature) sharedProgress(ctx context.Context, cs *care.Case) (*ChatProgressDTO, error) {
	progress := &ChatProgressDTO{}
	if cs.Episode == nil {
		return progress, nil
	}
	latest, err := scoresOf(f.DB, cs.Episode.ID).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if latest != nil {
		daysAgo := int(f.Today().Sub(care.DateOf(latest.RecordedAt)).Hours() / 24)
		progress.Barthel, progress.FIM, progress.ScoredDaysAgo = latest.Barthel, latest.Fim, &daysAgo
	}
	progress.ExercisesDoneIn14Days, err = f.DB.ExerciseResult.Query().Where(
		exerciseresult.EpisodeIDEQ(cs.Episode.ID), exerciseresult.ResultNEQ(exerciseresult.ResultNotDone),
		exerciseresult.DoneOnGTE(f.Today().AddDate(0, 0, 1-progressDays)),
	).Count(ctx)
	return progress, err
}

func (f *Feature) sharedRecord(ctx context.Context, cs *care.Case) (*ChatRecordDTO, error) {
	record := &ChatRecordDTO{Findings: []ChatFindingDTO{}}
	if cs.Episode == nil {
		return record, nil
	}
	clinicalStage, err := care.ConfirmedStage(ctx, f.DB, cs.Episode.ID)
	if err != nil {
		return nil, err
	}
	if clinicalStage != "" {
		record.ClinicalStage = (*string)(&clinicalStage)
	}
	staged, err := f.DB.StageAssessment.Query().Where(
		stageassessment.EpisodeIDEQ(cs.Episode.ID), stageassessment.TimeStageNotNil(),
	).Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return nil, err
	}
	if staged != nil {
		record.TimeStage = (*string)(staged.TimeStage)
	}

	examination, err := care.LatestExamination(ctx, f.DB, cs.Episode.ID)
	if err != nil || examination == nil {
		return record, err
	}
	record.StrokeType = (*string)(examination.StrokeType)
	record.AffectedSide = (*string)(examination.AffectedSide)
	findings, err := findingsOf(ctx, f.DB, examination.ID)
	if err != nil {
		return nil, err
	}
	for _, finding := range findings {
		record.Findings = append(record.Findings, ChatFindingDTO{
			FactorCode: finding.FactorCode, Answer: finding.Value, BodyRegion: finding.BodyRegion, Grade: finding.Grade,
		})
	}
	return record, nil
}
