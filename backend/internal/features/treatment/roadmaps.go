package treatment

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciselock"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type RoadmapDTO struct {
	ID               uuid.UUID        `json:"id"`
	EpisodeID        uuid.UUID        `json:"episode_id"`
	VersionNo        int              `json:"version_no"`
	Name             *string          `json:"name,omitempty" doc:"Only for staff. Versions from before names have none"`
	Status           string           `json:"status" enum:"draft,approved,rejected,outdated,archived,superseded" doc:"Superseded: the draft was saved again, as a later version"`
	Source           string           `json:"source" enum:"doctor,ai"`
	BasedOnVersionID *uuid.UUID       `json:"based_on_version_id"`
	ExaminationID    uuid.UUID        `json:"examination_id"`
	Items            []ItemDTO        `json:"items"`
	NeedsReviewAt    *time.Time       `json:"needs_review_at"`
	PausedAt         *time.Time       `json:"paused_at"`
	PauseReason      *string          `json:"pause_reason"`
	CreatedAt        time.Time        `json:"created_at"`
	ApprovedBy       *care.AccountRef `json:"approved_by"`
	ApprovedAt       *time.Time       `json:"approved_at"`

	ExerciseGroups []schema.GroupedExercise `json:"exercise_groups,omitempty" doc:"Every exercise and its group when this was drafted. Only for the main doctor, and not in a list of versions"`
	OrderWarnings  []string                 `json:"order_warnings,omitzero" doc:"Pairs of exercises the wrong way round. Shown and left out like exercise_groups"`

	DroppedSuggestions []schema.DroppedSuggestion `json:"dropped_suggestions,omitempty" doc:"What an AI suggested and was left out, and why. Only for the main doctor"`

	HasNewerExamination bool `json:"has_newer_examination,omitempty" doc:"An outdated draft that an earlier examination was the base of. Only in a list of versions"`
}

type ItemDTO struct {
	ID              uuid.UUID     `json:"id"`
	TechniqueID     uuid.UUID     `json:"technique_id"`
	BodyRegion      string        `json:"body_region" doc:"The limb it is done on; empty when it isn't about one"`
	Name            string        `json:"name" doc:"With the limb"`
	Skill           string        `json:"skill" enum:"physical,occupational,speech"`
	Position        int           `json:"position"`
	Group           *string       `json:"group" enum:"suitable,caution" doc:"Null until the approval groups it"`
	Origin          string        `json:"origin" enum:"ai,doctor"`
	Dose            *string       `json:"dose"`
	Frequency       *string       `json:"frequency"`
	StopSigns       *string       `json:"stop_signs"`
	SafetyNote      *string       `json:"safety_note"`
	IsHome          bool          `json:"is_home" doc:"Whether it may be done at home now"`
	HomeDays        []int         `json:"home_days" doc:"From 1 for Monday to 7 for Sunday"`
	HomeTimesPerDay *int          `json:"home_times_per_day"`
	HomeSupport     *string       `json:"home_support"`
	HomeStopWhen    *string       `json:"home_stop_when"`
	IsLocked        bool          `json:"is_locked"`
	Citations       []CitationDTO `json:"citations"`
	IsDoctorAdded   bool          `json:"is_doctor_added" doc:"Chosen by the doctor without a passage of a guideline"`
	IsSelfChecked   bool          `json:"is_self_checked" doc:"The doctor checked by hand what stands against it"`
	AIReason        *string       `json:"ai_reason,omitempty" doc:"Why an AI suggested it. Only for the main doctor"`
}

type CitationDTO struct {
	PassageID      int64  `json:"passage_id"`
	DocumentTitle  string `json:"document_title"`
	DocumentNumber string `json:"document_number"`
	Heading        string `json:"heading"`
	Quote          string `json:"quote"`
	Page           *int   `json:"page"`
	IsInForce      bool   `json:"is_in_force"`
}

type roadmapBody struct {
	Roadmap RoadmapDTO `json:"roadmap"`
}

// showRoadmap reads the version again, so the answer to a change equals the next read.
func (f *Feature) showRoadmap(ctx context.Context, actor care.Actor, id uuid.UUID) (*rest.Body[roadmapBody], error) {
	version, err := f.DB.RoadmapVersion.Query().Where(roadmapversion.IDEQ(id)).WithApprover().Only(ctx)
	if err != nil {
		return nil, err
	}
	dto, err := f.toDTO(ctx, version)
	if err != nil {
		return nil, err
	}
	if err := f.addGroups(ctx, actor, version, &dto); err != nil {
		return nil, err
	}
	if err := f.addSuggestionNotes(ctx, actor, version, &dto); err != nil {
		return nil, err
	}
	addName(actor, version, &dto)
	return rest.OK(roadmapBody{dto})
}

func (f *Feature) addGroups(ctx context.Context, actor care.Actor, version *ent.RoadmapVersion, dto *RoadmapDTO) error {
	if !seesDrafts(actor) {
		return nil
	}
	items, err := itemsOf(ctx, f.DB, version.ID)
	if err != nil {
		return err
	}
	dto.ExerciseGroups = version.ExerciseGroups
	dto.OrderWarnings = orderOfGroups(version.ExerciseGroups).warnings(items)
	return nil
}

func addName(actor care.Actor, version *ent.RoadmapVersion, dto *RoadmapDTO) {
	if !actor.IsPatientSide() {
		dto.Name = version.Name
	}
}

// toDTO needs the approver loaded.
func (f *Feature) toDTO(ctx context.Context, v *ent.RoadmapVersion) (RoadmapDTO, error) {
	var approver *care.AccountRef
	if v.Edges.Approver != nil {
		ref := care.ToAccountRef(v.Edges.Approver)
		approver = &ref
	}
	items, err := f.itemDTOs(ctx, v)
	return RoadmapDTO{
		ID: v.ID, EpisodeID: v.EpisodeID, VersionNo: v.VersionNo, Status: string(v.Status), Source: string(v.Source),
		BasedOnVersionID: v.BasedOnVersionID, ExaminationID: v.ClinicalRecordID, Items: items,
		NeedsReviewAt: v.NeedsReviewAt, PausedAt: v.PausedAt, PauseReason: v.PauseReason, CreatedAt: v.CreatedAt,
		ApprovedBy: approver, ApprovedAt: v.ApprovedAt,
	}, err
}

func itemsOf(ctx context.Context, db *ent.Client, versionID uuid.UUID) ([]*ent.RoadmapItem, error) {
	return db.RoadmapItem.Query().Where(roadmapitem.RoadmapVersionIDEQ(versionID)).
		Order(ent.Asc(roadmapitem.FieldPosition)).WithTechnique().All(ctx)
}

func idsOf(items []*ent.RoadmapItem) []uuid.UUID {
	ids := make([]uuid.UUID, len(items))
	for i, item := range items {
		ids[i] = item.ID
	}
	return ids
}

func (f *Feature) itemDTOs(ctx context.Context, v *ent.RoadmapVersion) ([]ItemDTO, error) {
	items, err := itemsOf(ctx, f.DB, v.ID)
	if err != nil {
		return nil, err
	}
	rows, err := f.DB.RoadmapCitation.Query().Where(roadmapcitation.RoadmapItemIDIn(idsOf(items)...)).
		Order(ent.Asc(roadmapcitation.FieldID)).
		WithPassage(func(q *ent.GuidelineChunkQuery) {
			q.WithRevision(func(q *ent.GuidelineRevisionQuery) { q.WithGuideline() })
		}).All(ctx)
	if err != nil {
		return nil, err
	}
	inForce, err := f.inForceAmong(ctx, f.DB, citedPassages(rows))
	if err != nil {
		return nil, err
	}
	citations := make(map[uuid.UUID][]CitationDTO)
	for _, row := range rows {
		passage := row.Edges.Passage
		document := passage.Edges.Revision.Edges.Guideline
		citations[row.RoadmapItemID] = append(citations[row.RoadmapItemID], CitationDTO{
			PassageID: passage.ID, DocumentTitle: document.Title, DocumentNumber: document.DocumentNumber,
			Heading: passage.Heading, Quote: row.Quote, Page: row.Page, IsInForce: inForce[passage.ID],
		})
	}
	limits, err := f.limitsOf(ctx, v, items)
	if err != nil {
		return nil, err
	}

	out := make([]ItemDTO, len(items))
	for i, item := range items {
		out[i] = ItemDTO{
			ID: item.ID, TechniqueID: item.TechniqueID, BodyRegion: item.BodyRegion, Name: item.Title,
			Skill: string(item.Edges.Technique.Skill), Position: item.Position, Group: (*string)(item.FitGroup), Origin: string(item.Origin),
			Dose: item.Dose, Frequency: item.Frequency, StopSigns: item.StopSigns, SafetyNote: item.SafetyNote,
			IsHome: limits.allowAtHome(item), HomeDays: item.HomeDays, HomeTimesPerDay: item.HomeTimesPerDay,
			HomeSupport: item.HomeSupport, HomeStopWhen: item.HomeStopWhen,
			IsLocked: limits.locked[item.ID], Citations: citations[item.ID],
			IsDoctorAdded: len(citations[item.ID]) == 0, IsSelfChecked: item.IsSelfChecked,
		}
		if out[i].Citations == nil {
			out[i].Citations = []CitationDTO{}
		}
	}
	return out, nil
}

// limits is what stops exercises of a version right now.
type limits struct {
	locked          map[uuid.UUID]bool
	notAtHome       map[uuid.UUID]bool
	isCautionHomeOK bool
}

func (l limits) allowAtHome(item *ent.RoadmapItem) bool {
	return item.IsHome && !l.notAtHome[item.ID] && (l.isCautionHomeOK || !isCaution(item))
}

func isCaution(item *ent.RoadmapItem) bool {
	return item.FitGroup != nil && *item.FitGroup == roadmapitem.FitGroupCaution
}

func (f *Feature) limitsOf(ctx context.Context, v *ent.RoadmapVersion, items []*ent.RoadmapItem) (limits, error) {
	l := limits{locked: map[uuid.UUID]bool{}, notAtHome: map[uuid.UUID]bool{}, isCautionHomeOK: true}
	// Nobody does a draft, so it shows what the doctor entered.
	if v.Status != roadmapversion.StatusApproved {
		return l, nil
	}
	var err error
	if l.isCautionHomeOK, err = settings.Allows(ctx, f.DB, "caution_exercises_at_home"); err != nil {
		return l, err
	}
	locks, err := f.DB.ExerciseLock.Query().
		Where(exerciselock.RoadmapItemIDIn(idsOf(items)...), exerciselock.UnlockedAtIsNil()).All(ctx)
	if err != nil {
		return l, err
	}
	for _, lock := range locks {
		if lock.IsHomeOnly {
			l.notAtHome[lock.RoadmapItemID] = true
		} else {
			l.locked[lock.RoadmapItemID] = true
		}
	}
	open, err := openAlert(ctx, f.DB, v.EpisodeID)
	if open != nil {
		for _, item := range items {
			l.locked[item.ID] = true
		}
	}
	return l, err
}

type currentBody struct {
	Roadmap           *RoadmapDTO       `json:"roadmap" doc:"Null while no version is approved"`
	IsTreatmentAgreed bool              `json:"is_treatment_agreed"`
	ClinicRefusal     *ClinicRefusalDTO `json:"clinic_refusal,omitempty" doc:"Set when the head said no about this version"`
}

// viewers are the clinic's side.
var viewers = []care.Party{
	{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
	{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
	{Relation: care.Therapist, Permission: rbac.RoadmapsView},
	{Relation: care.CoveringTherapist, Permission: rbac.RoadmapsView},
	{Relation: care.Staff, Permission: rbac.RoadmapsViewAll},
}

// current never shows a draft.
func (f *Feature) current(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[currentBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, append(slices.Clone(viewers),
		care.Party{Relation: care.Patient},
		care.Party{Relation: care.Decider},
		care.Party{Relation: care.Caregiver, Group: care.RoadmapGroup},
	)...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	version, err := care.ApprovedRoadmap(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	if version == nil {
		return rest.OK(currentBody{})
	}
	consent, err := care.LatestConsent(ctx, f.DB, version)
	if err != nil {
		return nil, err
	}
	dto, err := f.toDTO(ctx, version)
	if err != nil {
		return nil, err
	}
	isInForce, err := f.isInForce(ctx, f.DB, cs.Patient.ID, consent)
	if err != nil {
		return nil, err
	}
	refusal, err := f.clinicRefusal(ctx, actor, version, consent)
	if err != nil {
		return nil, err
	}
	addName(actor, version, &dto)
	return rest.OK(currentBody{&dto, isInForce, refusal})
}

var versionReaders = []care.Party{
	{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
	{Relation: care.Staff, Permission: rbac.RoadmapsViewAll},
}

func seesDrafts(actor care.Actor) bool { return actor.Is(care.MainDoctor) && !actor.IsOutsider }

// mayRead: only the main doctor sees what is still being decided or was turned down.
func mayRead(actor care.Actor, v *ent.RoadmapVersion) bool {
	return seesDrafts(actor) || v.Status == roadmapversion.StatusApproved || v.Status == roadmapversion.StatusArchived
}

type versionsBody struct {
	Versions []RoadmapDTO `json:"versions" doc:"Newest first"`
}

func (f *Feature) versions(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[versionsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, versionReaders...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(in.ID)).
		Order(ent.Desc(roadmapversion.FieldVersionNo)).WithApprover().All(ctx)
	if err != nil {
		return nil, err
	}
	latest, err := care.LatestExamination(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	out := []RoadmapDTO{}
	for _, version := range rows {
		if !mayRead(actor, version) {
			continue
		}
		dto, err := f.toDTO(ctx, version)
		if err != nil {
			return nil, err
		}
		if err := f.addSuggestionNotes(ctx, actor, version, &dto); err != nil {
			return nil, err
		}
		addName(actor, version, &dto)
		isOutdated := version.Status == roadmapversion.StatusOutdated
		dto.HasNewerExamination = isOutdated && latest != nil && latest.ID != version.ClinicalRecordID
		out = append(out, dto)
	}
	return rest.OK(versionsBody{out})
}

// ChangesDTO has the names of the exercises that differ from the version in use.
type ChangesDTO struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
}

type versionBody struct {
	Version            RoadmapDTO  `json:"version"`
	ChangesFromCurrent ChangesDTO  `json:"changes_from_current"`
	TreatmentConsent   *ConsentDTO `json:"treatment_consent" doc:"The latest decision that covers this version"`
}

func (f *Feature) version(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[versionBody], error) {
	actor, cs, version, err := f.openVersion(ctx, acc, in.ID, versionReaders...)
	if err != nil {
		return nil, err
	}
	if !mayRead(actor, version) {
		return nil, f.Refuse(ctx, acc, cs.Patient, "roadmap_version", in.ID)
	}
	if err := f.LogView(ctx, actor, cs, "roadmap_version", in.ID); err != nil {
		return nil, err
	}
	var out versionBody
	if out.ChangesFromCurrent, err = f.compareWithCurrent(ctx, version); err != nil {
		return nil, err
	}
	consent, err := care.LatestConsent(ctx, f.DB, version)
	if err != nil {
		return nil, err
	}
	if consent != nil {
		dto := toConsentDTO(consent)
		out.TreatmentConsent = &dto
	}
	if out.Version, err = f.toDTO(ctx, version); err != nil {
		return nil, err
	}
	if err := f.addGroups(ctx, actor, version, &out.Version); err != nil {
		return nil, err
	}
	if err := f.addSuggestionNotes(ctx, actor, version, &out.Version); err != nil {
		return nil, err
	}
	addName(actor, version, &out.Version)
	return rest.OK(out)
}

func (f *Feature) compareWithCurrent(ctx context.Context, version *ent.RoadmapVersion) (ChangesDTO, error) {
	changes := ChangesDTO{Added: []string{}, Removed: []string{}, Changed: []string{}}
	running, err := care.ApprovedRoadmap(ctx, f.DB, version.EpisodeID)
	if err != nil || running != nil && running.ID == version.ID {
		return changes, err
	}
	var before []*ent.RoadmapItem
	if running != nil {
		if before, err = itemsOf(ctx, f.DB, running.ID); err != nil {
			return changes, err
		}
	}
	after, err := itemsOf(ctx, f.DB, version.ID)
	if err != nil {
		return changes, err
	}
	for _, item := range after {
		if old := findExercise(before, exerciseOf(item)); old == nil {
			changes.Added = append(changes.Added, item.Title)
		} else if differs(old, item) {
			changes.Changed = append(changes.Changed, item.Title)
		}
	}
	for _, old := range before {
		if findExercise(after, exerciseOf(old)) == nil {
			changes.Removed = append(changes.Removed, old.Title)
		}
	}
	return changes, nil
}

// differs says whether anything the patient or the therapist must know about changed. The order doesn't count.
func differs(a, b *ent.RoadmapItem) bool {
	return !same(a.Dose, b.Dose) || !same(a.Frequency, b.Frequency) || !same(a.StopSigns, b.StopSigns) ||
		!same(a.SafetyNote, b.SafetyNote) || a.IsHome != b.IsHome || !slices.Equal(a.HomeDays, b.HomeDays) ||
		!same(a.HomeTimesPerDay, b.HomeTimesPerDay) || !same(a.HomeSupport, b.HomeSupport) ||
		!same(a.HomeStopWhen, b.HomeStopWhen)
}

func same[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }
