package treatment

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapcitation"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type ItemInput struct {
	TechniqueID     uuid.UUID `json:"technique_id"`
	BodyRegion      string    `json:"body_region,omitempty" enum:"left_arm,right_arm,left_leg,right_leg" doc:"Needed for an exercise that is done on one limb"`
	Dose            string    `json:"dose,omitempty" maxLength:"500" doc:"Approval needs it. Only the doctor writes it"`
	Frequency       string    `json:"frequency,omitempty" maxLength:"200"`
	StopSigns       string    `json:"stop_signs,omitempty" maxLength:"1000"`
	SafetyNote      string    `json:"safety_note,omitempty" maxLength:"1000" doc:"Approval needs it when the exercise needs caution"`
	IsSelfChecked   bool      `json:"is_self_checked,omitempty" doc:"The doctor checked by hand what stands against it. Approval needs it for an exercise that no rule covers"`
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

// toItem has what the doctor wrote. Without home training nothing about it stays.
func (in ItemInput) toItem() *ent.RoadmapItem {
	item := &ent.RoadmapItem{
		TechniqueID: in.TechniqueID, BodyRegion: in.BodyRegion, Dose: textOrNil(in.Dose), Frequency: textOrNil(in.Frequency),
		StopSigns: textOrNil(in.StopSigns), SafetyNote: textOrNil(in.SafetyNote), IsSelfChecked: in.IsSelfChecked, IsHome: in.IsHome, HomeDays: []int{},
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
		isSameItem := exerciseOf(item) == exerciseOf(written) && item.IsSelfChecked == written.IsSelfChecked
		if !isSameItem || differs(item, written) {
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
func (f *Feature) storeItems(
	ctx context.Context, db *ent.Client, draft *ent.RoadmapVersion, fits map[uuid.UUID]care.ExerciseFit, wanted []ItemInput,
	suggested suggestedByAI,
) error {
	var before []*ent.RoadmapItem
	if draft.BasedOnVersionID != nil {
		var err error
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
		create := db.RoadmapItem.Create().SetRoadmapVersionID(draft.ID).SetTechniqueID(t.ID).
			SetBodyRegion(item.BodyRegion).SetTitle(item.Title).SetPosition(i + 1).SetChange(change).SetNillableDose(item.Dose).SetNillableFrequency(item.Frequency).
			SetNillableStopSigns(item.StopSigns).SetFitGroup(group).SetNillableGroupReason(textOrNil(strings.Join(fit.Reasons, "\n"))).
			SetNillableSafetyNote(item.SafetyNote).SetIsSelfChecked(item.IsSelfChecked).SetIsHome(item.IsHome).SetHomeDays(item.HomeDays).
			SetNillableHomeTimesPerDay(item.HomeTimesPerDay).SetNillableHomeSupport(item.HomeSupport).
			SetNillableHomeStopWhen(item.HomeStopWhen)
		if reason, isSuggested := suggested[exerciseOf(item)]; isSuggested {
			create.SetOrigin(roadmapitem.OriginAi).SetNillableAiReason(reason)
		}
		stored, err := create.Save(ctx)
		if err != nil {
			return err
		}
		if err := f.cite(ctx, db, stored.ID, in.PassageIDs, field); err != nil {
			return err
		}
	}
	return nil
}

// cite copies the quotes from the guidelines, never from the request.
func (f *Feature) cite(ctx context.Context, db *ent.Client, itemID uuid.UUID, passages []int64, field string) error {
	for _, id := range passages {
		found, err := f.passagesInForce(ctx, db, id)
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return rest.Invalid(field+".passage_ids", "Đoạn trích này không còn hiệu lực trong thư viện.")
		}
		passage := found[0]
		err = db.RoadmapCitation.Create().SetRoadmapItemID(itemID).SetGuidelineChunkID(id).SetQuote(quoteOf(passage.Content)).
			SetPage(passage.FirstPage).Exec(ctx)
		if err != nil {
			return err
		}
	}
	return nil
}
