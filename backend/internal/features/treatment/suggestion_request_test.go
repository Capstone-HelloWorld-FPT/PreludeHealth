package treatment

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/stageassessment"
)

func candidate(number, region, name string, step int, passages ...*ent.GuidelineChunk) suggestionCandidate {
	option := OptionDTO{
		TechniqueID: uuid.New(), ProcedureNumber: number, BodyRegion: region, Name: name, Step: step,
		Reasons: []string{"Huyết áp của người bệnh cao"}, Reference: "Quy trình " + number,
	}
	return suggestionCandidate{option: option, passages: passages}
}

func TestOnlyWhatIsAllowedLeavesTheServer(t *testing.T) {
	strokeType, affectedSide := clinicalrecord.StrokeTypeIschemic, clinicalrecord.AffectedSideLeft
	onset := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	history, fitReason := "Tiểu đường 20 năm", "Con gái đưa đón"
	examination := &ent.ClinicalRecord{
		ID: uuid.New(), EpisodeID: uuid.New(), Diagnosis: "Trần Thị Bích, 0912345678", StrokeType: &strokeType,
		AffectedSide: &affectedSide, OnsetAt: &onset, MedicalHistory: &history, OutpatientFitReason: &fitReason,
		Comorbidities: []string{"Tăng huyết áp"}, CurrentMedicines: []string{"Amlodipin"}, CreatedBy: 981273,
	}
	timeStage := stageassessment.TimeStageEarlyRecovery
	sitting := &ent.GuidelineChunk{ID: 884422, Content: "Tập ngồi có người đỡ."}
	candidates := []suggestionCandidate{
		candidate("35", "", "Ngồi giữ thăng bằng", 1, sitting),
		candidate("42", "left_arm", "Vận động, tay trái", 2),
	}

	offer := offerOf(examination, stageassessment.ClinicalStageSpastic, &timeStage, candidates)
	sent, err := json.Marshal(offer.request)
	if err != nil {
		t.Fatal(err)
	}

	forbidden := []string{
		"Trần Thị Bích", "0912345678", history, fitReason, "Tăng huyết áp", "Amlodipin", "981273", "2026-11-30",
		"Huyết áp của người bệnh cao", examination.ID.String(), examination.EpisodeID.String(), "884422",
		candidates[0].option.TechniqueID.String(), "Vận động, tay trái",
	}
	for _, value := range forbidden {
		if strings.Contains(string(sent), value) {
			t.Errorf("%q was sent: %s", value, sent)
		}
	}

	var decoded any
	if err := json.Unmarshal(sent, &decoded); err != nil {
		t.Fatal(err)
	}
	allowed := []string{
		"affected_side", "body_region", "clinical_stage", "content", "exercises", "name", "number", "passages",
		"procedure_number", "step", "stroke_type", "time_stage",
	}
	if got := fieldsOf(decoded); !slices.Equal(got, allowed) {
		t.Errorf("sent the fields %v", got)
	}
}

func fieldsOf(value any) []string {
	found := map[string]bool{}
	var walk func(any)
	walk = func(value any) {
		switch typed := value.(type) {
		case map[string]any:
			for field, inside := range typed {
				found[field] = true
				walk(inside)
			}
		case []any:
			for _, inside := range typed {
				walk(inside)
			}
		}
	}
	walk(value)
	return slices.Sorted(maps.Keys(found))
}
