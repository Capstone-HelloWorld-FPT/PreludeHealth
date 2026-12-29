package treatment

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type ProposalDTO struct {
	ID                   uuid.UUID           `json:"id"`
	EpisodeID            uuid.UUID           `json:"episode_id"`
	Patient              care.PatientRef     `json:"patient"`
	Kind                 string              `json:"kind" enum:"clinical_stage,roadmap_change"`
	TargetStage          *string             `json:"target_stage" enum:"flaccid,spastic,integration"`
	Changes              []ProposedChangeDTO `json:"changes"`
	IsForEarlierVersion  bool                `json:"is_for_earlier_version" doc:"The roadmap changed after the therapist wrote this"`
	Reason               string              `json:"reason"`
	EvidenceSessionID    *uuid.UUID          `json:"evidence_session_id"`
	EvidenceAssessmentID *uuid.UUID          `json:"evidence_assessment_id"`
	Status               string              `json:"status" enum:"pending,accepted,rejected"`
	SentBy               care.AccountRef     `json:"sent_by"`
	CreatedAt            time.Time           `json:"created_at"`
	DecisionReason       *string             `json:"decision_reason"`
	DecidedAt            *time.Time          `json:"decided_at"`
}

type ProposedChangeDTO struct {
	Action      string    `json:"action" enum:"add,remove,reduce_dose,change"`
	TechniqueID uuid.UUID `json:"technique_id"`
	BodyRegion  string    `json:"body_region" doc:"Empty when the exercise isn't about a limb, or the doctor is to choose it"`
	Name        string    `json:"name" doc:"With the limb"`
	Note        string    `json:"note,omitempty"`
}

func withProposalDetails(q *ent.ProposalQuery) *ent.ProposalQuery {
	return q.WithTherapist().WithRoadmapVersion().WithEpisode(func(q *ent.TreatmentEpisodeQuery) { q.WithPatient() })
}

// toProposalDTOs needs what withProposalDetails loads.
func (f *Feature) toProposalDTOs(ctx context.Context, rows ...*ent.Proposal) ([]ProposalDTO, error) {
	var techniques []uuid.UUID
	for _, p := range rows {
		for _, change := range p.Changes {
			techniques = append(techniques, change.TechniqueID)
		}
	}
	names := make(map[uuid.UUID]string)
	if len(techniques) > 0 {
		found, err := f.DB.Technique.Query().Where(technique.IDIn(techniques...)).All(ctx)
		if err != nil {
			return nil, err
		}
		for _, it := range found {
			names[it.ID] = it.Name
		}
	}

	out := make([]ProposalDTO, len(rows))
	for i, p := range rows {
		version := p.Edges.RoadmapVersion
		changes := make([]ProposedChangeDTO, len(p.Changes))
		for j, change := range p.Changes {
			changes[j] = ProposedChangeDTO{
				Action: change.Action, TechniqueID: change.TechniqueID, BodyRegion: change.BodyRegion,
				Name: titleOn(names[change.TechniqueID], change.BodyRegion), Note: change.Note,
			}
		}
		out[i] = ProposalDTO{
			ID: p.ID, EpisodeID: p.EpisodeID, Patient: care.ToPatientRef(p.Edges.Episode.Edges.Patient),
			Kind: string(p.Kind), TargetStage: (*string)(p.TargetStage), Changes: changes,
			IsForEarlierVersion: version != nil && version.Status != roadmapversion.StatusApproved,
			Reason:              p.Reason, EvidenceSessionID: p.TherapySessionID, EvidenceAssessmentID: p.AssessmentID, Status: string(p.Status),
			SentBy:    care.ToAccountRef(p.Edges.Therapist),
			CreatedAt: p.CreatedAt, DecisionReason: p.DecisionReason, DecidedAt: p.DecidedAt,
		}
	}
	return out, nil
}

func (f *Feature) loadProposal(ctx context.Context, id uuid.UUID) (*ent.Proposal, error) {
	return withProposalDetails(f.DB.Proposal.Query().Where(proposal.IDEQ(id))).Only(ctx)
}

type ProposalListInput struct {
	rest.Page
	Status    string `query:"status" enum:"pending,accepted,rejected"`
	EpisodeID string `query:"episode_id" format:"uuid"`
}

type proposalsBody struct {
	Proposals  []ProposalDTO `json:"proposals" doc:"Newest first"`
	NextCursor *string       `json:"next_cursor"`
}

// listProposals shows a main doctor everything about their patients, and a therapist what they sent about theirs.
func (f *Feature) listProposals(ctx context.Context, acc *ent.Account, in *ProposalListInput) (*rest.Body[proposalsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ProposalsDecide, rbac.ProposalsSend); err != nil {
		return nil, err
	}
	query := withProposalDetails(f.DB.Proposal.Query()).Order(ent.Desc(proposal.FieldID)).Limit(in.Limit + 1)
	if err := f.LogListView(ctx, acc, "proposals"); err != nil {
		return nil, err
	}
	if !f.Checker.IsSuperAdmin(acc) {
		var mine []predicate.Proposal
		if decides, err := f.Holds(ctx, acc, rbac.ProposalsDecide); err != nil {
			return nil, err
		} else if decides {
			mine = append(mine, proposal.HasEpisodeWith(care.TreatsAsDoctor(acc.ID)))
		}
		if sends, err := f.Holds(ctx, acc, rbac.ProposalsSend); err != nil {
			return nil, err
		} else if sends {
			mine = append(mine, proposal.And(proposal.TherapistIDEQ(acc.ID), proposal.HasEpisodeWith(care.TreatsAsTherapist(acc.ID))))
		}
		query.Where(proposal.Or(mine...))
	}
	if in.Status != "" {
		query.Where(proposal.StatusEQ(proposal.Status(in.Status)))
	}
	if episodeID, err := uuid.Parse(in.EpisodeID); err == nil {
		query.Where(proposal.EpisodeIDEQ(episodeID))
	}
	if cursor, ok := in.After(); ok {
		query.Where(proposal.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(p *ent.Proposal) uuid.UUID { return p.ID })
	out, err := f.toProposalDTOs(ctx, rows...)
	if err != nil {
		return nil, err
	}
	return rest.OK(proposalsBody{out, next})
}

type ProposalInput struct {
	rest.ID
	Body struct {
		ClientKey            uuid.UUID     `json:"client_key"`
		Kind                 string        `json:"kind" enum:"clinical_stage,roadmap_change"`
		TargetStage          string        `json:"target_stage,omitempty" enum:"flaccid,spastic,integration"`
		Changes              []ChangeInput `json:"changes,omitempty"`
		Reason               string        `json:"reason" minLength:"1" pattern:"\\S"`
		EvidenceSessionID    *uuid.UUID    `json:"evidence_session_id,omitempty"`
		EvidenceAssessmentID *uuid.UUID    `json:"evidence_assessment_id,omitempty"`
	}
}

type ChangeInput struct {
	Action      string    `json:"action" enum:"add,remove,reduce_dose,change"`
	TechniqueID uuid.UUID `json:"technique_id"`
	BodyRegion  string    `json:"body_region,omitempty" enum:"left_arm,right_arm,left_leg,right_leg" doc:"May be left out only to add an exercise, for the doctor to choose"`
	Note        *string   `json:"note,omitempty" nullable:"true"`
}

type proposalBody struct {
	Proposal ProposalDTO `json:"proposal"`
}

func (f *Feature) sendProposal(ctx context.Context, acc *ent.Account, in *ProposalInput) (*rest.Body[proposalBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID, care.Party{Relation: care.Therapist, Permission: rbac.ProposalsSend})
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "proposal.send", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeProposal(ctx, db, actor, cs, in)
	})
	if err != nil {
		return nil, err
	}
	sent, err := f.loadProposal(ctx, id)
	if err != nil {
		return nil, err
	}
	dtos, err := f.toProposalDTOs(ctx, sent)
	if err != nil {
		return nil, err
	}
	return rest.OK(proposalBody{dtos[0]})
}

func (f *Feature) storeProposal(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ProposalInput) (uuid.UUID, error) {
	if err := cs.Lock(ctx, db); err != nil {
		return uuid.Nil, err
	}
	if err := cs.RequireActive(); err != nil {
		return uuid.Nil, err
	}
	// Whoever only scores the patient, or no longer treats them, proposes nothing.
	treating, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if !slices.Contains(treating, actor.Account.ID) {
		return uuid.Nil, rest.Refuse("not_assigned", "Chỉ kỹ thuật viên đang điều trị người bệnh này mới có thể gửi đề nghị thay đổi.")
	}
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if doctor == 0 {
		return uuid.Nil, rest.Refuse("wrong_state", "Đợt điều trị này chưa có bác sĩ chính.")
	}
	kind := proposal.Kind(in.Body.Kind)
	isPending, err := db.Proposal.Query().
		Where(proposal.EpisodeIDEQ(cs.Episode.ID), proposal.KindEQ(kind), proposal.StatusEQ(proposal.StatusPending)).Exist(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if isPending {
		return uuid.Nil, rest.Refuse("proposal_pending", "Bác sĩ chính vẫn còn một đề nghị cùng loại đang chờ xử lý.")
	}
	if id := in.Body.EvidenceSessionID; id != nil {
		isTheirs, err := db.TherapySession.Query().
			Where(therapysession.IDEQ(*id), therapysession.EpisodeIDEQ(cs.Episode.ID)).Exist(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if !isTheirs {
			return uuid.Nil, rest.Invalid("evidence_session_id", "Buổi tập này thuộc về đợt điều trị khác.")
		}
	}

	create := db.Proposal.Create().SetEpisodeID(cs.Episode.ID).SetTherapistID(actor.Account.ID).SetDoctorID(doctor).
		SetKind(kind).SetReason(in.Body.Reason).SetNillableTherapySessionID(in.Body.EvidenceSessionID).SetCreatedAt(f.Now())
	if kind == proposal.KindClinicalStage {
		err = f.setStageChange(ctx, db, cs, in, create)
	} else {
		err = f.setRoadmapChange(ctx, db, cs, in.Body.Changes, create)
	}
	if err != nil {
		return uuid.Nil, err
	}
	sent, err := create.Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, actionPrefix(sent)+".proposed", "proposal", sent.ID); err != nil {
		return uuid.Nil, err
	}
	return sent.ID, f.Tell(ctx, db, care.Notice{
		Type: "proposal.sent", Title: "Đề nghị mới từ KTV", Body: "KTV vừa gửi một đề nghị. Mở ứng dụng để xem.",
	}, doctor)
}

// setStageChange wants evidence: the latest Barthel score, from an assessment a doctor ordered.
func (f *Feature) setStageChange(ctx context.Context, db *ent.Client, cs *care.Case, in *ProposalInput, create *ent.ProposalCreate) error {
	target := in.Body.TargetStage
	if target == "" {
		return rest.Invalid("target_stage", "Hãy chọn giai đoạn bạn đề nghị.")
	}
	stage, err := care.ConfirmedStage(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if string(stage) == target {
		return rest.Invalid("target_stage", "Người bệnh hiện đã ở giai đoạn này.")
	}
	maxDays, err := settings.Number(ctx, db, "evidence_max_days")
	if err != nil {
		return err
	}
	score, err := db.StageAssessment.Query().
		Where(stageassessment.EpisodeIDEQ(cs.Episode.ID), stageassessment.OrderIDNotNil(), stageassessment.BarthelNotNil()).
		Order(ent.Desc(stageassessment.FieldRecordedAt, stageassessment.FieldID)).First(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if err != nil || care.DateOf(score.RecordedAt).Before(f.Today().AddDate(0, 0, -maxDays)) {
		return rest.Refuse("evidence_too_old", "Chưa có hoặc đã quá hạn lượng giá theo chỉ định gần nhất. Hãy lượng giá lại cho người bệnh trước.")
	}
	if id := in.Body.EvidenceAssessmentID; id != nil && *id != score.ID {
		return rest.Invalid("evidence_assessment_id", "Hãy sử dụng kết quả lượng giá gần nhất.")
	}
	create.SetTargetStage(proposal.TargetStage(target)).SetAssessmentID(score.ID)
	return nil
}

func (f *Feature) setRoadmapChange(ctx context.Context, db *ent.Client, cs *care.Case, changes []ChangeInput, create *ent.ProposalCreate) error {
	if len(changes) == 0 {
		return rest.Invalid("changes", "Hãy chọn ít nhất một bài tập.")
	}
	running, err := requireRunning(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	items, err := itemsOf(ctx, db, running.ID)
	if err != nil {
		return err
	}
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if examination == nil {
		return errNotExamined()
	}
	fits, err := f.ExerciseFits.For(ctx, db, examination.ID)
	if err != nil {
		return err
	}

	stored := make([]schema.RoadmapChange, len(changes))
	for i, change := range changes {
		stored[i] = schema.RoadmapChange{
			Action: change.Action, TechniqueID: change.TechniqueID, BodyRegion: change.BodyRegion, Note: care.Or0(change.Note),
		}
		isRepeated := slices.ContainsFunc(stored[:i], func(it schema.RoadmapChange) bool {
			return changedExercise(it) == changedExercise(stored[i])
		})
		if isRepeated {
			return errCannotChange(i)
		}
		if change.Action == "add" {
			err = checkAddition(ctx, db, items, fits[change.TechniqueID], stored[i], i)
		} else {
			err = checkChange(items, stored[i], i)
		}
		if err != nil {
			return err
		}
	}

	// Taking an exercise away or making it lighter is always worth asking.
	isForbidden := slices.ContainsFunc(stored, func(it schema.RoadmapChange) bool {
		addsWork := it.Action == "add" || it.Action == "change"
		return addsWork && isRuledOut(fits[it.TechniqueID], it.BodyRegion)
	})
	if isForbidden {
		return rest.Refuse("exercise_not_allowed", "Lần khám gần nhất không cho phép bài tập này. Hãy đề nghị bác sĩ khám lại người bệnh.")
	}
	create.SetRoadmapVersionID(running.ID).SetChanges(stored)
	return nil
}

func checkAddition(
	ctx context.Context, db *ent.Client, items []*ent.RoadmapItem, fit care.ExerciseFit, added schema.RoadmapChange, i int,
) error {
	isInUse, err := db.Technique.Query().Where(technique.IDEQ(added.TechniqueID), technique.IsActiveEQ(true)).Exist(ctx)
	if err != nil {
		return err
	}
	if !isInUse || findExercise(items, changedExercise(added)) != nil {
		return errCannotChange(i)
	}
	if added.BodyRegion == "" {
		return nil
	}
	if problem := regionProblem(fit, added.BodyRegion); problem != "" {
		return rest.Invalid(fmt.Sprintf("changes[%d].body_region", i), problem)
	}
	return nil
}

func checkChange(items []*ent.RoadmapItem, changed schema.RoadmapChange, i int) error {
	if findExercise(items, changedExercise(changed)) != nil {
		return nil
	}
	isThereByLimb := slices.ContainsFunc(items, func(item *ent.RoadmapItem) bool {
		return item.TechniqueID == changed.TechniqueID && item.BodyRegion != ""
	})
	if changed.BodyRegion == "" && isThereByLimb {
		return rest.Invalid(fmt.Sprintf("changes[%d].body_region", i), chooseRegion)
	}
	return errCannotChange(i)
}

func errCannotChange(i int) error {
	return rest.Invalid(fmt.Sprintf("changes[%d].technique_id", i), "Không thể thay đổi bài tập này theo cách đã chọn.")
}

// actionPrefix keeps the two kinds of proposal apart in the log.
func actionPrefix(p *ent.Proposal) string {
	if p.Kind == proposal.KindClinicalStage {
		return "stage_change"
	}
	return "roadmap_change"
}

func requireRunning(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.RoadmapVersion, error) {
	running, err := care.ApprovedRoadmap(ctx, db, episodeID)
	if err == nil && running == nil {
		err = rest.Refuse("roadmap_not_approved", "Người bệnh chưa có lộ trình được duyệt.")
	}
	return running, err
}
