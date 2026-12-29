package treatment

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ProposalDecisionInput struct {
	rest.ID
	Body struct {
		Accepted             bool             `json:"accepted"`
		Reason               string           `json:"reason,omitempty" doc:"Required to reject, or to choose another stage"`
		TargetStage          string           `json:"target_stage,omitempty" enum:"flaccid,spastic,integration" doc:"Another stage than the proposed one"`
		AcceptedChanges      []AcceptedChange `json:"accepted_changes,omitempty" doc:"Only these exercises of the proposal; all of them when left out"`
		AcceptedTechniqueIDs []uuid.UUID      `json:"accepted_technique_ids,omitempty" doc:"The same without limbs. Refused when one of them stands for several exercises of the proposal"`
	}
}

type AcceptedChange struct {
	TechniqueID uuid.UUID `json:"technique_id"`
	BodyRegion  string    `json:"body_region,omitempty"`
}

type proposalDecisionBody struct {
	Proposal      ProposalDTO `json:"proposal"`
	ExaminationID *uuid.UUID  `json:"examination_id" doc:"The examination that accepting a stage created"`
	DraftID       *uuid.UUID  `json:"draft_id" doc:"The draft that accepting a roadmap change created"`
}

func (f *Feature) decideProposal(ctx context.Context, acc *ent.Account, in *ProposalDecisionInput) (*rest.Body[proposalDecisionBody], error) {
	id := in.ID.ID
	sent, err := f.DB.Proposal.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	cs, err := f.Case(ctx, f.DB, sent.EpisodeID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, cs.Patient, "proposal", id, care.Party{Relation: care.MainDoctor, Permission: rbac.ProposalsDecide})
	if err != nil {
		return nil, err
	}
	if !in.Body.Accepted && strings.TrimSpace(in.Body.Reason) == "" {
		return nil, rest.Invalid("reason", "Hãy ghi rõ lý do từ chối.")
	}
	if err := f.InTx(ctx, func(db *ent.Client) error { return f.storeProposalDecision(ctx, db, actor, cs, in) }); err != nil {
		return nil, err
	}
	decided, err := f.loadProposal(ctx, id)
	if err != nil {
		return nil, err
	}
	dtos, err := f.toProposalDTOs(ctx, decided)
	if err != nil {
		return nil, err
	}
	return rest.OK(proposalDecisionBody{dtos[0], decided.ClinicalRecordID, decided.DraftID})
}

func (f *Feature) storeProposalDecision(ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *ProposalDecisionInput) error {
	if err := cs.Lock(ctx, db); err != nil {
		return err
	}
	sent, err := db.Proposal.Get(ctx, in.ID.ID)
	if err != nil {
		return err
	}
	wanted, action := proposal.StatusAccepted, actionPrefix(sent)+".accepted"
	if !in.Body.Accepted {
		wanted, action = proposal.StatusRejected, actionPrefix(sent)+".rejected"
	}
	if sent.Status == wanted {
		return nil
	}
	if sent.Status != proposal.StatusPending {
		return rest.Refuse("wrong_state", "Đề nghị này đã được quyết định rồi.")
	}

	update := sent.Update().SetStatus(wanted).SetDecidedAt(f.Now()).SetDoctorID(actor.Account.ID)
	reason := strings.TrimSpace(in.Body.Reason)
	if reason != "" {
		update.SetDecisionReason(reason)
	}
	if in.Body.Accepted {
		if err := cs.RequireActive(); err != nil {
			return err
		}
		if sent.Kind == proposal.KindClinicalStage {
			stage := string(*sent.TargetStage)
			if chosen := in.Body.TargetStage; chosen != "" && chosen != stage {
				if reason == "" {
					return rest.Invalid("reason", "Hãy ghi rõ lý do chọn giai đoạn khác.")
				}
				stage = chosen
			}
			examinationID, err := f.storeStage(ctx, db, actor, cs, stageassessment.ClinicalStage(stage), reason)
			if err != nil {
				return err
			}
			update.SetClinicalRecordID(examinationID)
		} else {
			accepted, err := in.acceptedAmong(sent.Changes)
			if err != nil {
				return err
			}
			draftID, err := f.draftFrom(ctx, db, actor, cs, sent, accepted)
			if err != nil {
				return err
			}
			update.SetDraftID(draftID)
		}
	}
	if err := update.Exec(ctx); err != nil {
		return err
	}
	if err := f.Log(ctx, db, actor, cs, action, "proposal", sent.ID); err != nil {
		return err
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "proposal.decided", Title: "Đề nghị đã có quyết định", Body: "Bác sĩ đã trả lời đề nghị của bạn. Mở ứng dụng để xem.",
	}, sent.TherapistID)
}

func (in *ProposalDecisionInput) acceptedAmong(proposed []schema.RoadmapChange) ([]schema.RoadmapChange, error) {
	field := "accepted_changes"
	var accepted []schema.RoadmapChange
	switch {
	case in.Body.AcceptedChanges != nil:
		for _, change := range proposed {
			if slices.Contains(in.Body.AcceptedChanges, AcceptedChange{change.TechniqueID, change.BodyRegion}) {
				accepted = append(accepted, change)
			}
		}
	case in.Body.AcceptedTechniqueIDs != nil:
		field = "accepted_technique_ids"
		for _, change := range proposed {
			if !slices.Contains(in.Body.AcceptedTechniqueIDs, change.TechniqueID) {
				continue
			}
			isAmbiguous := slices.ContainsFunc(accepted, func(it schema.RoadmapChange) bool { return it.TechniqueID == change.TechniqueID })
			if isAmbiguous {
				return nil, rest.Invalid(field, "Đề nghị có bài này ở nhiều vùng. Hãy tải lại trang rồi chọn từng vùng.")
			}
			accepted = append(accepted, change)
		}
	default:
		accepted = proposed
	}
	if len(accepted) == 0 {
		return nil, rest.Invalid(field, "Hãy chọn ít nhất một bài tập trong đề nghị.")
	}
	return accepted, nil
}

// draftFrom copies the running version with the accepted changes. The doctor completes and approves it like any other
// draft: a new exercise has no dose yet, and a changed one keeps the old dose until the doctor writes another.
func (f *Feature) draftFrom(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, sent *ent.Proposal, changes []schema.RoadmapChange,
) (uuid.UUID, error) {
	if err := mayDraft(ctx, db, cs); err != nil {
		return uuid.Nil, err
	}
	if err := requireNoDraft(ctx, db, sent.EpisodeID); err != nil {
		return uuid.Nil, err
	}
	running, err := requireRunning(ctx, db, sent.EpisodeID)
	if err != nil {
		return uuid.Nil, err
	}
	latest, err := db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(sent.EpisodeID)).
		Order(ent.Desc(roadmapversion.FieldVersionNo)).First(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	examination, err := care.LatestExamination(ctx, db, sent.EpisodeID)
	if err != nil {
		return uuid.Nil, err
	}
	draft, err := db.RoadmapVersion.Create().SetEpisodeID(sent.EpisodeID).SetVersionNo(latest.VersionNo + 1).
		SetClinicalRecordID(examination.ID).SetBasedOnVersionID(running.ID).SetCreatedBy(actor.Account.ID).SetCreatedAt(f.Now()).
		Save(ctx)
	if err != nil {
		return uuid.Nil, err
	}

	items, err := itemsOf(ctx, db, running.ID)
	if err != nil {
		return uuid.Nil, err
	}
	position := 0
	for _, item := range items {
		position = item.Position
		kind := roadmapitem.ChangeKept
		if i := slices.IndexFunc(changes, func(it schema.RoadmapChange) bool { return changedExercise(it) == exerciseOf(item) }); i >= 0 {
			switch changes[i].Action {
			case "remove":
				continue
			case "reduce_dose", "change":
				kind = roadmapitem.ChangeChanged
			}
		}
		if err := copyItem(ctx, db, draft.ID, item, kind); err != nil {
			return uuid.Nil, err
		}
	}
	for _, change := range changes {
		if change.Action != "add" || findExercise(items, changedExercise(change)) != nil {
			continue
		}
		technique, err := db.Technique.Get(ctx, change.TechniqueID)
		if err != nil {
			return uuid.Nil, err
		}
		position++
		err = db.RoadmapItem.Create().SetRoadmapVersionID(draft.ID).SetTechniqueID(change.TechniqueID).
			SetBodyRegion(change.BodyRegion).SetTitle(titleOn(technique.Name, change.BodyRegion)).SetPosition(position).Exec(ctx)
		if err != nil {
			return uuid.Nil, err
		}
	}
	return draft.ID, nil
}

func copyItem(ctx context.Context, db *ent.Client, versionID uuid.UUID, item *ent.RoadmapItem, change roadmapitem.Change) error {
	copied, err := db.RoadmapItem.Create().SetRoadmapVersionID(versionID).SetTechniqueID(item.TechniqueID).
		SetBodyRegion(item.BodyRegion).SetTitle(item.Title).SetPosition(item.Position).SetChange(change).SetOrigin(item.Origin).SetNillableDose(item.Dose).
		SetNillableFrequency(item.Frequency).SetNillableStopSigns(item.StopSigns).SetNillableFitGroup(item.FitGroup).
		SetNillableGroupReason(item.GroupReason).SetNillableSafetyNote(item.SafetyNote).SetIsHome(item.IsHome).
		SetHomeDays(item.HomeDays).SetNillableHomeTimesPerDay(item.HomeTimesPerDay).SetNillableHomeSupport(item.HomeSupport).
		SetNillableHomeStopWhen(item.HomeStopWhen).Save(ctx)
	if err != nil {
		return err
	}
	citations, err := db.RoadmapCitation.Query().Where(roadmapcitation.RoadmapItemIDEQ(item.ID)).
		Order(ent.Asc(roadmapcitation.FieldID)).All(ctx)
	if err != nil {
		return err
	}
	return db.RoadmapCitation.MapCreateBulk(citations, func(create *ent.RoadmapCitationCreate, i int) {
		it := citations[i]
		create.SetRoadmapItemID(copied.ID).SetGuidelineChunkID(it.GuidelineChunkID).SetQuote(it.Quote).SetNillablePage(it.Page)
	}).Exec(ctx)
}
