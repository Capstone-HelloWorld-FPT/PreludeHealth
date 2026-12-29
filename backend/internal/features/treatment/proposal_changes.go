package treatment

import (
	"context"
	"fmt"
	"slices"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/technique"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

func (f *Feature) setRoadmapChange(ctx context.Context, db *ent.Client, cs *care.Case, changes []ChangeInput, create *ent.ProposalCreate) error {
	if len(changes) == 0 {
		return rest.Invalid("changes", "Hãy chọn ít nhất một bài tập.")
	}
	running, err := requireRunning(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	items, err := itemsOf(ctx, db, running.ID)
	if err != nil {
		return err
	}
	examination, err := care.LatestExamination(ctx, db, cs.Episode.ID)
	if err != nil {
		return err
	}
	if examination == nil {
		return errNotExamined()
	}
	fits, err := f.ExerciseFits.For(ctx, db, examination.ID)
	if err != nil {
		return err
	}

	stored := make([]schema.RoadmapChange, len(changes))
	for i, change := range changes {
		stored[i] = schema.RoadmapChange{
			Action: change.Action, TechniqueID: change.TechniqueID, BodyRegion: change.BodyRegion, Note: care.Or0(change.Note),
		}
		isRepeated := slices.ContainsFunc(stored[:i], func(it schema.RoadmapChange) bool {
			return changedExercise(it) == changedExercise(stored[i])
		})
		if isRepeated {
			return errCannotChange(i)
		}
		if change.Action == "add" {
			err = checkAddition(ctx, db, items, fits[change.TechniqueID], stored[i], i)
		} else {
			err = checkChange(items, stored[i], i)
		}
		if err != nil {
			return err
		}
	}

	// Taking an exercise away or making it lighter is always worth asking.
	isForbidden := slices.ContainsFunc(stored, func(it schema.RoadmapChange) bool {
		addsWork := it.Action == "add" || it.Action == "change"
		return addsWork && isRuledOut(fits[it.TechniqueID], it.BodyRegion)
	})
	if isForbidden {
		return rest.Refuse("exercise_not_allowed", "Lần khám gần nhất không cho phép bài tập này. Hãy đề nghị bác sĩ khám lại người bệnh.")
	}
	create.SetRoadmapVersionID(running.ID).SetChanges(stored)
	return nil
}

func checkAddition(
	ctx context.Context, db *ent.Client, items []*ent.RoadmapItem, fit care.ExerciseFit, added schema.RoadmapChange, i int,
) error {
	isInUse, err := db.Technique.Query().Where(technique.IDEQ(added.TechniqueID), technique.IsActiveEQ(true)).Exist(ctx)
	if err != nil {
		return err
	}
	if !isInUse || findExercise(items, changedExercise(added)) != nil {
		return errCannotChange(i)
	}
	if added.BodyRegion == "" {
		return nil
	}
	if problem := regionProblem(fit, added.BodyRegion); problem != "" {
		return rest.Invalid(fmt.Sprintf("changes[%d].body_region", i), problem)
	}
	return nil
}

func checkChange(items []*ent.RoadmapItem, changed schema.RoadmapChange, i int) error {
	if findExercise(items, changedExercise(changed)) != nil {
		return nil
	}
	isThereByLimb := slices.ContainsFunc(items, func(item *ent.RoadmapItem) bool {
		return item.TechniqueID == changed.TechniqueID && item.BodyRegion != ""
	})
	if changed.BodyRegion == "" && isThereByLimb {
		return rest.Invalid(fmt.Sprintf("changes[%d].body_region", i), chooseRegion)
	}
	return errCannotChange(i)
}

func errCannotChange(i int) error {
	return rest.Invalid(fmt.Sprintf("changes[%d].technique_id", i), "Không thể thay đổi bài tập này theo cách đã chọn.")
}
