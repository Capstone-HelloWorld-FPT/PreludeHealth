package treatment

import (
	"fmt"
	"slices"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/care"
)

type exerciseOrder map[uuid.UUID][]uuid.UUID

func orderOfFits(fits map[uuid.UUID]care.ExerciseFit) exerciseOrder {
	order := make(exerciseOrder, len(fits))
	for id, fit := range fits {
		order[id] = fit.After
	}
	return order
}

func orderOfGroups(groups []schema.GroupedExercise) exerciseOrder {
	order := make(exerciseOrder, len(groups))
	for _, exercise := range groups {
		order[exercise.TechniqueID] = exercise.Prerequisites
	}
	return order
}

func (order exerciseOrder) step(id uuid.UUID) int {
	last := 0
	for _, before := range order[id] {
		last = max(last, order.step(before))
	}
	return last + 1
}

func (order exerciseOrder) hasBasis(id uuid.UUID) bool {
	if len(order[id]) > 0 {
		return true
	}
	for _, before := range order {
		if slices.Contains(before, id) {
			return true
		}
	}
	return false
}

func (order exerciseOrder) needs(id, first uuid.UUID) bool {
	return slices.ContainsFunc(order[id], func(before uuid.UUID) bool {
		return before == first || order.needs(before, first)
	})
}

func (order exerciseOrder) warnings(items []*ent.RoadmapItem) []string {
	warnings := []string{}
	for i, earlier := range items {
		for _, later := range items[i+1:] {
			if order.needs(earlier.TechniqueID, later.TechniqueID) {
				warnings = append(warnings, fmt.Sprintf("%s đang xếp trước %s.", earlier.Title, later.Title))
			}
		}
	}
	return warnings
}
