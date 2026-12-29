package treatment

import (
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/care"
)

type exercise struct {
	techniqueID uuid.UUID
	bodyRegion  string
}

func exerciseOf(item *ent.RoadmapItem) exercise { return exercise{item.TechniqueID, item.BodyRegion} }

func changedExercise(change schema.RoadmapChange) exercise {
	return exercise{change.TechniqueID, change.BodyRegion}
}

func findExercise(items []*ent.RoadmapItem, wanted exercise) *ent.RoadmapItem {
	i := slices.IndexFunc(items, func(item *ent.RoadmapItem) bool { return exerciseOf(item) == wanted })
	if i < 0 {
		return nil
	}
	return items[i]
}

func titleOn(name, bodyRegion string) string {
	limb := care.LimbName(bodyRegion)
	if limb == "" {
		return name
	}
	return name + ", " + limb
}

const chooseRegion = "Hãy chọn vùng tập cho bài này."

func regionProblem(fit care.ExerciseFit, bodyRegion string) string {
	_, isDoneThere := fit.Regions[bodyRegion]
	isByLimb := len(fit.Regions) > 0
	switch {
	case isByLimb && !isDoneThere:
		return chooseRegion
	case !isByLimb && bodyRegion != "":
		return "Bài này không tập theo vùng."
	default:
		return ""
	}
}

func isRuledOut(fit care.ExerciseFit, bodyRegion string) bool {
	if bodyRegion != "" || len(fit.Regions) == 0 {
		group := fit.In(bodyRegion).Group
		return group == care.FitLocked || group == care.FitNotYet
	}
	for region := range fit.Regions {
		if !isRuledOut(fit, region) {
			return false
		}
	}
	return true
}
