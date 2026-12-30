package treatment

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
)

func TestOrderFollowsWhatComesBefore(t *testing.T) {
	sit, rise, stand, walk, swallow := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	order := exerciseOrder{sit: nil, rise: {sit}, stand: {sit}, walk: {rise, stand}, swallow: nil}

	for id, step := range map[uuid.UUID]int{sit: 1, rise: 2, stand: 2, walk: 3, swallow: 1} {
		if got := order.step(id); got != step {
			t.Errorf("step %d, want %d", got, step)
		}
	}
	if !order.hasBasis(sit) || !order.hasBasis(walk) || order.hasBasis(swallow) {
		t.Error("the wrong exercises have a place in the order")
	}

	item := func(id uuid.UUID, title string) *ent.RoadmapItem {
		return &ent.RoadmapItem{TechniqueID: id, Title: title}
	}
	backwards := []*ent.RoadmapItem{item(walk, "Đi"), item(swallow, "Nuốt"), item(sit, "Ngồi")}
	if got := order.warnings(backwards); !slices.Equal(got, []string{"Đi đang xếp trước Ngồi."}) {
		t.Errorf("warnings %v", got)
	}
	slices.Reverse(backwards)
	if got := order.warnings(backwards); len(got) != 0 {
		t.Errorf("warned about the right order: %v", got)
	}
}
