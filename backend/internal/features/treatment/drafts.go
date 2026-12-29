package treatment

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type OptionDTO struct {
	TechniqueID     uuid.UUID  `json:"technique_id"`
	BodyRegion      string     `json:"body_region" doc:"The limb; empty when the exercise isn't about one"`
	Name            string     `json:"name" doc:"With the limb"`
	ProcedureNumber string     `json:"procedure_number" doc:"Empty for an exercise the guideline's table doesn't cover"`
	Skill           string     `json:"skill" enum:"physical,occupational,speech"`
	Reference       string     `json:"reference"`
	UsualTime       string     `json:"usual_time"`
	Group           string     `json:"group" enum:"suitable,caution,missing_data,not_yet,locked"`
	Reasons         []string   `json:"reasons" doc:"Those that decided the group"`
	Causes          []CauseDTO `json:"causes" doc:"Everything in the examination that stands against it, the strictest kind first"`
	NotStated       []string   `json:"not_stated" doc:"Which of locks and cautions the guideline leaves blank"`
}

type CauseDTO struct {
	Kind       string `json:"kind" enum:"lock,not_yet,missing,caution"`
	Reason     string `json:"reason"`
	FactorCode string `json:"factor_code"`
	BodyRegion string `json:"body_region"`
	Value      string `json:"value" doc:"The answer in the examination, or unknown"`
	Grade      *int   `json:"grade"`
}

type optionsBody struct {
	Blocked *string     `json:"blocked" doc:"Why no roadmap may be drafted now, or null"`
	Options []OptionDTO `json:"options" doc:"Every exercise in use, those that suit the patient first"`
}

var groupOrder = []care.FitGroup{care.FitSuitable, care.FitCaution, care.FitMissingData, care.FitNotYet, care.FitLocked}

// options groups the exercises by the latest examination.
func (f *Feature) options(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[optionsBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID, approver)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, cs, "treatment_episode", in.ID); err != nil {
		return nil, err
	}
	out := optionsBody{Options: []OptionDTO{}}
	err = mayDraft(ctx, f.DB, cs)
	if refusal, ok := errors.AsType[*rest.Refusal](err); ok {
		out.Blocked = &refusal.Detail
	} else if err != nil {
		return nil, err
	}
	examination, err := care.LatestExamination(ctx, f.DB, in.ID)
	if err != nil {
		return nil, err
	}
	if examination == nil {
		return rest.OK(out)
	}
	fits, err := f.ExerciseFits.For(ctx, f.DB, examination.ID)
	if err != nil {
		return nil, err
	}
	inUse, err := f.DB.Technique.Query().Where(technique.IsActiveEQ(true)).Order(ent.Asc(technique.FieldCode)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range inUse {
		out.Options = append(out.Options, optionsOf(t, fits[t.ID])...)
	}
	slices.SortStableFunc(out.Options, func(a, b OptionDTO) int {
		return slices.Index(groupOrder, care.FitGroup(a.Group)) - slices.Index(groupOrder, care.FitGroup(b.Group))
	})
	return rest.OK(out)
}

func optionsOf(t *ent.Technique, fit care.ExerciseFit) []OptionDTO {
	if len(fit.Regions) == 0 {
		return []OptionDTO{toOption(t, "", fit)}
	}
	var options []OptionDTO
	for _, limb := range care.Limbs {
		if onLimb, isDoneThere := fit.Regions[limb]; isDoneThere {
			options = append(options, toOption(t, limb, onLimb))
		}
	}
	return options
}

func toOption(t *ent.Technique, bodyRegion string, fit care.ExerciseFit) OptionDTO {
	option := OptionDTO{
		TechniqueID: t.ID, BodyRegion: bodyRegion, Name: titleOn(t.Name, bodyRegion), Skill: string(t.Skill),
		Reference: t.Reference, UsualTime: t.UsualTime, Group: string(cmp.Or(fit.Group, care.FitMissingData)),
		Reasons: append([]string{}, fit.Reasons...), Causes: make([]CauseDTO, len(fit.Causes)),
		NotStated: append([]string{}, fit.NotStated...),
	}
	if !fit.NeedsSelfCheck {
		option.ProcedureNumber = t.Code
	}
	for i, cause := range fit.Causes {
		option.Causes[i] = CauseDTO{
			Kind: string(cause.Kind), Reason: cause.Reason, FactorCode: cause.FactorCode, BodyRegion: cause.BodyRegion,
			Value: cause.Value, Grade: cause.Grade,
		}
	}
	return option
}

// mayDraft refuses while the patient may not be treated here at all.
func mayDraft(ctx context.Context, db *ent.Client, cs *care.Case) error {
	if err := cs.RequireActive(); err != nil {
		return err
	}
	if _, err := requireFit(ctx, db, cs.Episode); err != nil {
		return err
	}
	stage, err := care.ConfirmedStage(ctx, db, cs.Episode.ID)
	if err == nil && stage == "" {
		err = rest.Refuse("missing_data", "Giai đoạn lâm sàng chưa được xác nhận.")
	}
	return err
}

type SourcesInput struct {
	rest.ID
	TechniqueIDs []uuid.UUID `query:"technique_ids" required:"true" maxItems:"12"`
}

type SourceDTO struct {
	TechniqueID uuid.UUID     `json:"technique_id"`
	Citations   []CitationDTO `json:"citations" doc:"Passages of guidelines in force that name the exercise"`
}

type sourcesBody struct {
	Sources []SourceDTO `json:"sources"`
}

// sources looks the exercises up in the guidelines. Only their names leave this server, nothing about the patient.
func (f *Feature) sources(ctx context.Context, acc *ent.Account, in *SourcesInput) (*rest.Body[sourcesBody], error) {
	if _, _, err := f.openEpisode(ctx, acc, in.ID.ID, approver); err != nil {
		return nil, err
	}
	if f.Library == nil {
		return nil, rest.NotConnected("tìm kiếm hướng dẫn chuyên môn")
	}
	techniques, err := f.DB.Technique.Query().Where(technique.IDIn(in.TechniqueIDs...)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := []SourceDTO{}
	for _, t := range techniques {
		found, err := f.Library.Search(ctx, "Kỹ thuật "+t.Name)
		if err != nil {
			return nil, err
		}
		source := SourceDTO{TechniqueID: t.ID, Citations: []CitationDTO{}}
		name := strings.ToLower(t.Name)
		for _, passage := range found {
			text := strings.ToLower(passage.Heading + "\n" + passage.Content)
			if len(source.Citations) < 2 && strings.Contains(text, name) {
				page := passage.FirstPage
				source.Citations = append(source.Citations, CitationDTO{
					PassageID: passage.ChunkID, DocumentTitle: passage.Title, DocumentNumber: passage.DocumentNumber,
					Heading: passage.Heading, Quote: quoteOf(passage.Content), Page: &page,
				})
			}
		}
		out = append(out, source)
	}
	return rest.OK(sourcesBody{out})
}

// quoteOf keeps enough of a passage to recognise it.
func quoteOf(content string) string {
	runes := []rune(strings.TrimSpace(content))
	if len(runes) <= 600 {
		return string(runes)
	}
	return string(runes[:600]) + "…"
}

type ItemInput struct {
	TechniqueID     uuid.UUID `json:"technique_id"`
	BodyRegion      string    `json:"body_region,omitempty" enum:"left_arm,right_arm,left_leg,right_leg" doc:"Needed for an exercise that is done on one limb"`
	Dose            string    `json:"dose,omitempty" maxLength:"500" doc:"Approval needs it. Only the doctor writes it"`
	Frequency       string    `json:"frequency,omitempty" maxLength:"200"`
	StopSigns       string    `json:"stop_signs,omitempty" maxLength:"1000"`
	SafetyNote      string    `json:"safety_note,omitempty" maxLength:"1000" doc:"Approval needs it when the exercise needs caution"`
	IsHome          bool      `json:"is_home"`
	HomeDays        []int     `json:"home_days,omitempty" maxItems:"7" doc:"From 1 for Monday to 7 for Sunday"`
	HomeTimesPerDay *int      `json:"home_times_per_day,omitempty" minimum:"1" maximum:"10"`
	HomeSupport     string    `json:"home_support,omitempty" maxLength:"500"`
	HomeStopWhen    string    `json:"home_stop_when,omitempty" maxLength:"500"`
	PassageIDs      []int64   `json:"passage_ids,omitempty" maxItems:"5"`
}

type DraftItems struct {
	Items []ItemInput `json:"items" minItems:"1" maxItems:"30" doc:"In the order to do them"`
}

type DraftInput struct {
	rest.ID
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		DraftItems
	}
}

type RedraftInput struct {
	rest.ID
	Body DraftItems
}

// requireNoDraft keeps an episode to one draft at a time.
func requireNoDraft(ctx context.Context, db *ent.Client, episodeID uuid.UUID) error {
	hasDraft, err := db.RoadmapVersion.Query().
		Where(roadmapversion.EpisodeIDEQ(episodeID), roadmapversion.StatusEQ(roadmapversion.StatusDraft)).Exist(ctx)
	if err == nil && hasDraft {
		err = rest.Refuse("draft_exists", "Đã có một bản nháp đang mở. Hãy sửa hoặc duyệt/từ chối bản đó trước.")
	}
	return err
}

// createDraft starts a new version. Nobody but the main doctor sees it until they approve it.
func (f *Feature) createDraft(ctx context.Context, acc *ent.Account, in *DraftInput) (*rest.Body[roadmapBody], error) {
	actor, cs, err := f.openEpisode(ctx, acc, in.ID.ID, approver)
	if err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "roadmap.draft", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		if err := mayDraft(ctx, db, cs); err != nil {
			return uuid.Nil, err
		}
		versions := db.RoadmapVersion.Query().Where(roadmapversion.EpisodeIDEQ(cs.Episode.ID))
		if err := requireNoDraft(ctx, db, cs.Episode.ID); err != nil {
			return uuid.Nil, err
		}
		versionNo := 1
		latest, err := versions.Order(ent.Desc(roadmapversion.FieldVersionNo)).First(ctx)
		if err == nil {
			versionNo = latest.VersionNo + 1
		} else if !ent.IsNotFound(err) {
			return uuid.Nil, err
		}
		examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		create := db.RoadmapVersion.Create().SetEpisodeID(cs.Episode.ID).SetVersionNo(versionNo).
			SetClinicalRecordID(examination.ID).SetCreatedBy(acc.ID).SetCreatedAt(f.Now())
		running, err := care.ApprovedRoadmap(ctx, db, cs.Episode.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if running != nil {
			create.SetBasedOnVersionID(running.ID)
		}
		draft, err := create.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.storeItems(ctx, db, draft, in.Body.Items); err != nil {
			return uuid.Nil, err
		}
		return draft.ID, f.Log(ctx, db, actor, cs, "roadmap.drafted", "roadmap_version", draft.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, id)
}

// changeDraft replaces the exercises of a draft.
func (f *Feature) changeDraft(ctx context.Context, acc *ent.Account, in *RedraftInput) (*rest.Body[roadmapBody], error) {
	actor, cs, _, err := f.openVersion(ctx, acc, in.ID.ID, approver)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := cs.Lock(ctx, db); err != nil {
			return err
		}
		draft, err := db.RoadmapVersion.Get(ctx, in.ID.ID)
		if err != nil {
			return err
		}
		if err := requireDraft(draft); err != nil {
			return err
		}
		isSame, err := isDraftedAs(ctx, db, draft.ID, in.Body.Items)
		if err != nil || isSame {
			return err
		}
		ofDraft := roadmapitem.RoadmapVersionIDEQ(draft.ID)
		if _, err := db.RoadmapCitation.Delete().Where(roadmapcitation.HasRoadmapItemWith(ofDraft)).Exec(ctx); err != nil {
			return err
		}
		if _, err := db.RoadmapItem.Delete().Where(ofDraft).Exec(ctx); err != nil {
			return err
		}
		if err := f.storeItems(ctx, db, draft, in.Body.Items); err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "roadmap.draft_changed", "roadmap_version", draft.ID)
	})
	if err != nil {
		return nil, err
	}
	return f.showRoadmap(ctx, in.ID.ID)
}

// toItem has what the doctor wrote. Without home training nothing about it stays.
func (in ItemInput) toItem() *ent.RoadmapItem {
	item := &ent.RoadmapItem{
		TechniqueID: in.TechniqueID, BodyRegion: in.BodyRegion, Dose: textOrNil(in.Dose), Frequency: textOrNil(in.Frequency),
		StopSigns: textOrNil(in.StopSigns), SafetyNote: textOrNil(in.SafetyNote), IsHome: in.IsHome, HomeDays: []int{},
	}
	if in.IsHome {
		item.HomeDays = append(item.HomeDays, in.HomeDays...)
		slices.Sort(item.HomeDays)
		item.HomeDays = slices.Compact(item.HomeDays)
		item.HomeTimesPerDay = in.HomeTimesPerDay
		item.HomeSupport, item.HomeStopWhen = textOrNil(in.HomeSupport), textOrNil(in.HomeStopWhen)
	}
	return item
}

func isDraftedAs(ctx context.Context, db *ent.Client, id uuid.UUID, wanted []ItemInput) (bool, error) {
	items, err := itemsOf(ctx, db, id)
	if err != nil || len(items) != len(wanted) {
		return false, err
	}
	for i, item := range items {
		written := wanted[i].toItem()
		if exerciseOf(item) != exerciseOf(written) || differs(item, written) {
			return false, nil
		}
		var passages []int64
		err := db.RoadmapCitation.Query().Where(roadmapcitation.RoadmapItemIDEQ(item.ID)).Order(ent.Asc(roadmapcitation.FieldID)).
			Select(roadmapcitation.FieldGuidelineChunkID).Scan(ctx, &passages)
		if err != nil || !slices.Equal(passages, wanted[i].PassageIDs) {
			return false, err
		}
	}
	return true, nil
}

// storeItems refuses exercises that the latest examination rules out, so nobody works on a draft that can't be approved.
func (f *Feature) storeItems(ctx context.Context, db *ent.Client, draft *ent.RoadmapVersion, wanted []ItemInput) error {
	fits, err := f.ExerciseFits.For(ctx, db, draft.ClinicalRecordID)
	if err != nil {
		return err
	}
	var before []*ent.RoadmapItem
	if draft.BasedOnVersionID != nil {
		if before, err = itemsOf(ctx, db, *draft.BasedOnVersionID); err != nil {
			return err
		}
	}
	for i, in := range wanted {
		field := fmt.Sprintf("items[%d]", i)
		item := in.toItem()
		isRepeated := slices.ContainsFunc(wanted[:i], func(it ItemInput) bool { return it.TechniqueID == in.TechniqueID && it.BodyRegion == in.BodyRegion })
		if isRepeated {
			return rest.Invalid(field+".technique_id", "Mỗi bài tập chỉ được thêm một lần.")
		}
		if slices.ContainsFunc(in.HomeDays, func(day int) bool { return day < 1 || day > 7 }) {
			return rest.Invalid(field+".home_days", "Hãy chọn các ngày từ thứ Hai đến Chủ nhật.")
		}
		t, err := db.Technique.Query().Where(technique.IDEQ(in.TechniqueID), technique.IsActiveEQ(true)).Only(ctx)
		if ent.IsNotFound(err) {
			return rest.Invalid(field+".technique_id", "Bài tập này hiện không còn được sử dụng.")
		}
		if err != nil {
			return err
		}
		if problem := regionProblem(fits[t.ID], in.BodyRegion); problem != "" {
			return rest.Invalid(field+".body_region", problem)
		}
		item.Title = titleOn(t.Name, in.BodyRegion)
		fit := fits[t.ID].In(in.BodyRegion)
		group, err := groupOf(item, fit.Group)
		if err != nil {
			return err
		}
		change := roadmapitem.ChangeNew
		if old := findExercise(before, exerciseOf(item)); old != nil {
			change = roadmapitem.ChangeKept
			if differs(old, item) {
				change = roadmapitem.ChangeChanged
			}
		}
		stored, err := db.RoadmapItem.Create().SetRoadmapVersionID(draft.ID).SetTechniqueID(t.ID).
			SetBodyRegion(item.BodyRegion).SetTitle(item.Title).SetPosition(i + 1).SetChange(change).SetNillableDose(item.Dose).SetNillableFrequency(item.Frequency).
			SetNillableStopSigns(item.StopSigns).SetFitGroup(group).SetNillableGroupReason(textOrNil(strings.Join(fit.Reasons, "\n"))).
			SetNillableSafetyNote(item.SafetyNote).SetIsHome(item.IsHome).SetHomeDays(item.HomeDays).
			SetNillableHomeTimesPerDay(item.HomeTimesPerDay).SetNillableHomeSupport(item.HomeSupport).
			SetNillableHomeStopWhen(item.HomeStopWhen).Save(ctx)
		if err != nil {
			return err
		}
		if err := cite(ctx, db, stored.ID, in.PassageIDs, field); err != nil {
			return err
		}
	}
	return nil
}

// cite copies the quotes from the guidelines, never from the request.
func cite(ctx context.Context, db *ent.Client, itemID uuid.UUID, passages []int64, field string) error {
	for _, id := range passages {
		passage, err := db.GuidelineChunk.Query().Where(guidelinechunk.IDEQ(id), guidelinechunk.HasRevisionWith(
			guidelinerevision.StatusEQ(guidelinerevision.StatusPublished))).Only(ctx)
		if ent.IsNotFound(err) {
			return rest.Invalid(field+".passage_ids", "Đoạn trích này không còn trong thư viện.")
		}
		if err != nil {
			return err
		}
		err = db.RoadmapCitation.Create().SetRoadmapItemID(itemID).SetGuidelineChunkID(id).SetQuote(quoteOf(passage.Content)).
			SetPage(passage.FirstPage).Exec(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}
