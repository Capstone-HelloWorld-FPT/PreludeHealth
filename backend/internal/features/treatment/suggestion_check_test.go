package treatment

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/stageassessment"
	"preludehealth/backend/internal/platform/care"
)

func offerOfCandidates(candidates ...suggestionCandidate) suggestionOffer {
	return offerOf(&ent.ClinicalRecord{}, stageassessment.ClinicalStageSpastic, nil, candidates)
}

func suggested(number string, passages ...int) care.SuggestedExercise {
	return care.SuggestedExercise{ProcedureNumber: number, PassageNumbers: passages}
}

func TestOnlyWhatWasOfferedWithItsOwnPassageIsKept(t *testing.T) {
	sitting := &ent.GuidelineChunk{ID: 10, Content: "Tập ngồi"}
	standing := &ent.GuidelineChunk{ID: 20, Content: "Tập đứng"}
	walking := &ent.GuidelineChunk{ID: 30, Content: "Tập đi"}
	offer := offerOfCandidates(
		candidate("35", "", "Ngồi", 1, sitting),
		candidate("37", "", "Đứng", 2, standing),
		candidate("32", "", "Đi", 3, walking),
	)
	locked := suggested("45", 1)
	otherLimb := care.SuggestedExercise{ProcedureNumber: "35", BodyRegion: "left_arm", PassageNumbers: []int{1}}

	kept, dropped := offer.check([]care.SuggestedExercise{
		suggested("37", 2, 1, 2), locked, otherLimb, suggested("32", 1), suggested("35", 1), suggested("35", 1),
	})

	if len(kept) != 2 || kept[0].item.TechniqueID != offer.techniqueIDs[0] || kept[1].item.TechniqueID != offer.techniqueIDs[1] {
		t.Fatalf("kept %v", kept)
	}
	if !slices.Equal(kept[0].item.PassageIDs, []int64{10}) || !slices.Equal(kept[1].item.PassageIDs, []int64{20}) {
		t.Errorf("cited %v and %v", kept[0].item.PassageIDs, kept[1].item.PassageIDs)
	}
	want := []schema.DroppedSuggestion{
		{Name: outsideOfferName, Reason: droppedNotOffered},
		{Name: "Đi", Reason: droppedNoCitation},
		{Name: "Ngồi", Reason: droppedRepeated},
	}
	if !slices.Equal(dropped, want) {
		t.Errorf("dropped %v", dropped)
	}
}

func TestASuggestionSetsNothingThatOnlyTheDoctorWrites(t *testing.T) {
	passage := &ent.GuidelineChunk{ID: 10, Content: "Tập ngồi"}
	offer := offerOfCandidates(candidate("35", "", "Ngồi", 1, passage))
	long := suggested("35", 1)
	long.Reason = "  " + strings.Repeat("ộ", 600)

	kept, _ := offer.check([]care.SuggestedExercise{long})

	item := kept[0].item
	if item.Dose != "" || item.Frequency != "" || item.IsHome || item.HomeDays != nil || item.HomeTimesPerDay != nil {
		t.Errorf("the suggestion filled in %+v", item)
	}
	if kept[0].reason != strings.Repeat("ộ", 500) {
		t.Errorf("the reason has %d letters", len([]rune(kept[0].reason)))
	}
}

func TestADraftIsNotOfferedMoreThanItCanHold(t *testing.T) {
	passage := &ent.GuidelineChunk{ID: 10, Content: "Tập"}
	var candidates []suggestionCandidate
	var answers []care.SuggestedExercise
	for i := range 31 {
		number := strconv.Itoa(i + 1)
		candidates = append(candidates, candidate(number, "", "Bài "+number, 1, passage))
		answers = append(answers, suggested(number, 1))
	}

	kept, dropped := offerOfCandidates(candidates...).check(answers)

	if len(kept) != 30 || len(dropped) != 1 || dropped[0].Reason != droppedTooMany {
		t.Errorf("kept %d, dropped %v", len(kept), dropped)
	}
}
