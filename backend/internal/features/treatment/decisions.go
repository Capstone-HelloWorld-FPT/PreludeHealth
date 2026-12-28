package treatment

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type DecisionInput struct {
	rest.ID
	Body struct {
		Approved bool   `json:"approved"`
		Reason   string `json:"reason,omitempty" doc:"Required to reject"`
	}
}

func (f *Feature) decide(ctx context.Context, acc *ent.Account, in *DecisionInput) (*rest.Body[roadmapBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, in.ID.ID, approver)
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Body.Reason)
	if !in.Body.Approved && reason == "" {
		return nil, rest.Invalid("reason", "Hãy ghi rõ lý do từ chối bản nháp này.")
	}
	if in.Body.Approved {
		err = f.approve(ctx, actor, cs, in.ID.ID)
	} else {
		err = f.reject(ctx, actor, cs, in.ID.ID, reason)
	}
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, in.ID.ID)
}

func (f *Feature) reject(ctx context.Context, actor care.Actor, cs *care.Case, id uuid.UUID, reason string) error {
	return f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		version, err := db.RoadmapVersion.Get(ctx, id)
		if err != nil || version.Status == roadmapversion.StatusRejected {
			return err
		}
		if err := requireDraft(version); err != nil {
			return err
		}
		if err := version.Update().SetStatus(roadmapversion.StatusRejected).SetRejectionReason(reason).Exec(ctx); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "roadmap.rejected", "roadmap_version", id)
	})
}

// approve checks everything again, against the latest examination.
func (f *Feature) approve(ctx context.Context, actor care.Actor, cs *care.Case, id uuid.UUID) error {
	var refusal error
	err := f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		version, err := db.RoadmapVersion.Get(ctx, id)
		if err != nil || version.Status == roadmapversion.StatusApproved {
			return err
		}
		if err := requireDraft(version); err != nil {
			return err
		}
		if err := cs.RequireActive(); err != nil {
			return err
		}
		items, err := itemsOf(ctx, db, id)
		if err != nil {
			return err
		}
		isInUse, err := f.areSourcesInUse(ctx, db, items)
		if err != nil {
			return err
		}
		if !isInUse {
			// The draft stays outdated even though the approval fails, so this commits before it refuses.
			refusal = rest.Refuse("source_inactive", "Một bài tập trích dẫn tài liệu không còn hiệu lực. Hãy tạo bản nháp mới.")
			return version.Update().SetStatus(roadmapversion.StatusOutdated).Exec(ctx)
		}

		examination, err := requireFit(ctx, db, cs.Episode.ID)
		if err != nil {
			return err
		}
		if err := f.checkItems(ctx, db, examination, items); err != nil {
			return err
		}
		consentRoot, err := f.replaceRunning(ctx, db, actor, cs, version, items)
		if err != nil {
			return err
		}
		err = version.Update().SetStatus(roadmapversion.StatusApproved).SetApprovedBy(actor.Account.ID).SetApprovedAt(f.Now()).
			SetClinicalRecordID(examination.ID).SetConsentRootID(consentRoot).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.Log(ctx, db, actor, cs, "roadmap.approved", "roadmap_version", id); err != nil {
			return err
		}
		return f.tellAboutApproval(ctx, db, cs)
	})
	if err != nil {
		return err
	}
	return refusal
}

func (f *Feature) tellAboutApproval(ctx context.Context, db *ent.Client, cs *care.Case) error {
	news := care.Notice{Type: "roadmap.approved", Title: "Lộ trình mới", Body: "Có lộ trình mới được duyệt. Mở ứng dụng để xem."}
	therapists, err := care.TherapistIDs(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if err := f.Tell(ctx, db, news, therapists...); err != nil {
		return err
	}
	_, err = f.TellPatientSide(ctx, db, cs.Patient, care.RoadmapGroup, news)
	return err
}

func requireDraft(version *ent.RoadmapVersion) error {
	switch version.Status {
	case roadmapversion.StatusDraft:
		return nil
	case roadmapversion.StatusOutdated:
		return rest.Refuse("draft_outdated", "Lần khám hoặc tài liệu nguồn đã thay đổi sau khi tạo bản nháp này. Hãy tạo bản nháp mới.")
	default:
		return rest.Refuse("wrong_state", "Chỉ bản nháp mới có thể duyệt hoặc từ chối.")
	}
}

// areSourcesInUse checks that every technique is active, and that every passage they rest on is published and in force.
func (f *Feature) areSourcesInUse(ctx context.Context, db *ent.Client, items []*ent.RoadmapItem) (bool, error) {
	cited, err := db.RoadmapCitation.Query().Where(roadmapcitation.RoadmapItemIDIn(idsOf(items)...)).All(ctx)
	if err != nil {
		return false, err
	}
	passages := make(map[int64]bool)
	for _, citation := range cited {
		passages[citation.GuidelineChunkID] = true
	}
	for _, item := range items {
		technique := item.Edges.Technique
		if !technique.IsActive {
			return false, nil
		}
		if technique.GuidelineChunkID != nil {
			passages[*technique.GuidelineChunkID] = true
		}
	}
	if len(passages) == 0 {
		return true, nil
	}
	inForce := guideline.EffectiveOnLTE(f.Today())
	inUse, err := db.GuidelineChunk.Query().Where(
		guidelinechunk.IDIn(slices.Collect(maps.Keys(passages))...),
		guidelinechunk.HasRevisionWith(
			guidelinerevision.StatusEQ(guidelinerevision.StatusPublished),
			guidelinerevision.HasGuidelineWith(inForce, guideline.Not(guideline.HasReplacedOrAmendedByWith(
				guidelinerelation.KindEQ(guidelinerelation.KindReplaces), guidelinerelation.HasGuidelineWith(inForce),
			))),
		),
	).Count(ctx)
	return inUse == len(passages), err
}

// requireFit returns the latest examination, if it allows outpatient treatment at all.
func requireFit(ctx context.Context, db *ent.Client, episodeID uuid.UUID) (*ent.ClinicalRecord, error) {
	examination, err := care.LatestExamination(ctx, db, episodeID)
	switch {
	case err != nil:
		return nil, err
	case examination == nil:
		return nil, errNotExamined()
	case !examination.IsStroke:
		return nil, rest.Refuse("not_stroke", "Chẩn đoán không phải là đột quỵ.")
	case isEmergency(examination):
		return nil, rest.Refuse("new_stroke_suspected", "Ở lần khám gần nhất có nghi ngờ đột quỵ mới hoặc mới khởi phát chưa đầy 24 giờ.")
	case examination.IsOutpatientFit == nil || !*examination.IsOutpatientFit:
		return nil, rest.Refuse("not_outpatient_fit", "Chưa có bác sĩ xác nhận người bệnh đủ điều kiện điều trị ngoại trú.")
	}
	return examination, nil
}

func errNotExamined() error {
	return rest.Refuse("missing_data", "Người bệnh chưa được khám.")
}

// checkItems groups every exercise again and refuses the first one that may not be approved.
func (f *Feature) checkItems(ctx context.Context, db *ent.Client, examination *ent.ClinicalRecord, items []*ent.RoadmapItem) error {
	stage, err := care.ConfirmedStage(ctx, db, examination.EpisodeID)
	if err != nil {
		return err
	}
	if stage == "" || len(items) == 0 {
		return rest.Refuse("missing_data", "Lộ trình cần có giai đoạn đã xác nhận và ít nhất một bài tập.")
	}
	isCautionHomeOK, err := settings.Allows(ctx, db, "caution_exercises_at_home")
	if err != nil {
		return err
	}
	fits, err := f.ExerciseFits.For(ctx, db, examination.ID)
	if err != nil {
		return err
	}
	for i, item := range items {
		fit := fits[item.TechniqueID]
		group, err := groupOf(item, fit.Group)
		if err != nil {
			return err
		}
		if err := checkWrittenParts(item, group, isCautionHomeOK); err != nil {
			return err
		}
		update := item.Update().SetFitGroup(group).ClearGroupReason()
		if len(fit.Reasons) > 0 {
			update.SetGroupReason(strings.Join(fit.Reasons, "\n"))
		}
		if items[i], err = update.Save(ctx); err != nil {
			return err
		}
	}
	return nil
}

func groupOf(item *ent.RoadmapItem, fit care.FitGroup) (roadmapitem.FitGroup, error) {
	switch fit {
	case care.FitSuitable:
		return roadmapitem.FitGroupSuitable, nil
	case care.FitCaution:
		return roadmapitem.FitGroupCaution, nil
	case care.FitNotYet, care.FitLocked:
		return "", refuseItem("exercise_not_allowed", "Bài tập này không được phép theo lần khám gần nhất: %s.", item)
	default:
		return "", refuseItem("missing_data", "Lần khám chưa đủ thông tin cho bài tập này: %s.", item)
	}
}

func refuseItem(code, message string, item *ent.RoadmapItem) error {
	return rest.Refuse(code, fmt.Sprintf(message, item.Title))
}

// checkWrittenParts wants what only the doctor can write; the system never fills it in.
func checkWrittenParts(item *ent.RoadmapItem, group roadmapitem.FitGroup, isCautionHomeOK bool) error {
	isBlank := func(text *string) bool { return text == nil || strings.TrimSpace(*text) == "" }
	hasNoHomePlan := len(item.HomeDays) == 0 || item.HomeTimesPerDay == nil || *item.HomeTimesPerDay < 1
	hasNoHomeNote := isBlank(item.HomeSupport) || isBlank(item.HomeStopWhen)
	switch {
	case isBlank(item.Dose):
		return refuseItem("dose_missing", "Hãy ghi liều lượng cho bài tập: %s.", item)
	case item.IsHome && hasNoHomePlan:
		return refuseItem("home_plan_missing", "Hãy chọn ngày và số lần tập tại nhà mỗi ngày cho: %s.", item)
	case group == roadmapitem.FitGroupSuitable:
		return nil
	case item.IsHome && !isCautionHomeOK:
		return refuseItem("caution_not_allowed_at_home", "Phòng khám không cho phép tập bài này tại nhà: %s.", item)
	case isBlank(item.SafetyNote) || item.IsHome && hasNoHomeNote:
		return refuseItem("safety_note_missing", "Hãy ghi lý do và cách bảo đảm an toàn cho bài tập: %s.", item)
	}
	return nil
}

// replaceRunning archives the version in use and keeps what must survive it: locks set by alerts, and treatment
// consents. It returns the version whose consents cover the new one.
func (f *Feature) replaceRunning(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, version *ent.RoadmapVersion, items []*ent.RoadmapItem,
) (uuid.UUID, error) {
	running, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
	if err != nil || running == nil {
		return version.ID, err
	}
	before, err := itemsOf(ctx, db, running.ID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := running.Update().SetStatus(roadmapversion.StatusArchived).Exec(ctx); err != nil {
		return uuid.Nil, err
	}
	if err := carryAlertLocks(ctx, db, before, items); err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "roadmap.replaced", "roadmap_version", running.ID); err != nil {
		return uuid.Nil, err
	}
	if addsTechniqueOrRisk(before, items) {
		return version.ID, nil
	}
	if running.ConsentRootID == nil {
		return running.ID, nil
	}
	return *running.ConsentRootID, nil
}

// addsTechniqueOrRisk says whether the patient must be asked again. The dose is free text, so a higher one can't be
// noticed.
func addsTechniqueOrRisk(before, after []*ent.RoadmapItem) bool {
	for _, item := range after {
		old := findTechnique(before, item.TechniqueID)
		if old == nil || isCaution(item) && !isCaution(old) {
			return true
		}
		if item.IsHome && (!old.IsHome || len(item.HomeDays) > len(old.HomeDays) ||
			old.HomeTimesPerDay == nil || *item.HomeTimesPerDay > *old.HomeTimesPerDay) {
			return true
		}
	}
	return false
}

// carryAlertLocks keeps a new version from quietly reopening an exercise that an alert locked.
func carryAlertLocks(ctx context.Context, db *ent.Client, before, after []*ent.RoadmapItem) error {
	locks, err := db.ExerciseLock.Query().Where(
		exerciselock.RoadmapItemIDIn(idsOf(before)...), exerciselock.ReasonEQ(exerciselock.ReasonAlert), exerciselock.UnlockedAtIsNil(),
	).WithRoadmapItem().All(ctx)
	if err != nil {
		return err
	}
	var carried []*ent.ExerciseLockCreate
	for _, lock := range locks {
		if item := findTechnique(after, lock.Edges.RoadmapItem.TechniqueID); item != nil {
			carried = append(carried, db.ExerciseLock.Create().SetPatientID(lock.PatientID).SetRoadmapItemID(item.ID).
				SetReason(lock.Reason).SetIsHomeOnly(lock.IsHomeOnly).SetLockedAt(lock.LockedAt))
		}
	}
	return db.ExerciseLock.CreateBulk(carried...).Exec(ctx)
}
