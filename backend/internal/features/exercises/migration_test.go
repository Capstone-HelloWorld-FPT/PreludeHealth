package exercises

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/dbtest"
)

var storedFirst = []string{"32", "34", "35", "36", "37", "42"}

func TestEveryExerciseOfTheTableIsStoredOutOfUse(t *testing.T) {
	db, _ := dbtest.New(t)
	ctx := context.Background()
	for _, r := range catalogue {
		stored := db.Technique.Query().Where(technique.CodeEQ(r.code)).OnlyX(ctx)
		page := r.page
		if slices.Contains(storedFirst, r.code) {
			page++
		}
		source := fmt.Sprintf("quy trình %s, trang %d", r.code, page)
		if stored.Name != r.name || !strings.HasSuffix(stored.Reference, source) || stored.IsActive {
			t.Errorf("%s: %q, %q, in use %v", r.code, stored.Name, stored.Reference, stored.IsActive)
		}
	}
	if count := db.Technique.Query().CountX(ctx); count != len(catalogue) {
		t.Errorf("%d exercises are stored for %d rules", count, len(catalogue))
	}
}
