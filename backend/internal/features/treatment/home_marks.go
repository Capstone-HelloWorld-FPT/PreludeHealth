package treatment

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exerciseresult"
	"preludehealth/backend/ent/roadmapitem"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

// A mark kept on the phone without a network may arrive this late; lateAfter is when it counts as late at all.
const (
	oldestMark = 7 * 24 * time.Hour
	lateAfter  = 5 * time.Minute
)

type HomeResult struct {
	ClientKey uuid.UUID  `json:"client_key"`
	Result    string     `json:"result" enum:"done,partial,not_done"`
	Reason    string     `json:"reason,omitempty" maxLength:"500"`
	DoneAt    *time.Time `json:"done_at,omitempty" doc:"When it was done, for a mark sent later; now when left out"`
}

type HomeResultInput struct {
	rest.ID
	Body HomeResult
}

// recordAtHome keeps one answer for each time of the day.
func (f *Feature) recordAtHome(ctx context.Context, acc *ent.Account, in *HomeResultInput) (*rest.Body[myExercisesBody], error) {
	actor, person, cs, err := f.mine(ctx, acc)
	if err != nil {
		return nil, err
	}
	return f.storeAtHome(ctx, acc, actor, person, cs, in.ID.ID, in.Body)
}

func (f *Feature) storeAtHome(
	ctx context.Context, acc *ent.Account, actor care.Actor, person *ent.Patient, cs *care.Case, itemID uuid.UUID, said HomeResult,
) (*rest.Body[myExercisesBody], error) {
	if cs == nil {
		return nil, rest.Refuse("no_roadmap", "Chưa có lộ trình nào được duyệt.")
	}
	doneAt := f.Now()
	if said.DoneAt != nil {
		doneAt = *said.DoneAt
	}
	if doneAt.After(f.Now().Add(lateAfter)) || doneAt.Before(f.Now().Add(-oldestMark)) {
		return nil, rest.Invalid("done_at", "Giờ tập phải nằm trong 7 ngày qua.")
	}
	_, err := f.Once(ctx, acc.ID, said.ClientKey, "exercise.record", func(db *ent.Client) (uuid.UUID, error) {
		if err := cs.Lock(ctx, db); err != nil {
			return uuid.Nil, err
		}
		day := care.DateOf(doneAt)
		isStopped, err := f.homeRefusal(ctx, db, person, cs, itemID, day)
		if err != nil {
			// A mark from before the exercise was stopped is kept all the same, and the main doctor is told.
			if _, isRefusal := errors.AsType[*rest.Refusal](err); !isRefusal || f.Now().Sub(doneAt) < lateAfter || !isStopped {
				return uuid.Nil, err
			}
		}
		isLate := err != nil
		stored, err := db.ExerciseResult.Create().SetEpisodeID(cs.Episode.ID).SetRoadmapItemID(itemID).
			SetResult(exerciseresult.Result(said.Result)).SetNillableReason(textOrNil(said.Reason)).SetDoneOn(day).
			SetDoneAt(doneAt).SetRecordedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.Log(ctx, db, actor, cs, "exercise.recorded", "exercise_result", stored.ID); err != nil {
			return uuid.Nil, err
		}
		if !isLate {
			return stored.ID, nil
		}
		return stored.ID, f.tellMainDoctor(ctx, db, cs, care.Notice{
			Type: "exercise.marked_after_stop", Title: "Có đánh dấu gửi muộn cho bài đã dừng",
			Body: "Người bệnh đã tập một bài hiện đang dừng. Mở ứng dụng để xem.",
		})
	})
	if err != nil {
		return nil, err
	}
	return f.exercisesOf(ctx, person, cs)
}

// homeRefusal says why the exercise can't be marked for that day. isStopped is true when it was part of the roadmap and
// something stops it now, so a mark from before may still be kept.
func (f *Feature) homeRefusal(
	ctx context.Context, db *ent.Client, person *ent.Patient, cs *care.Case, itemID uuid.UUID, day time.Time,
) (isStopped bool, err error) {
	if person.TrainingAddress == nil {
		return false, rest.Refuse("no_address", "Phòng khám cần bổ sung địa chỉ nơi bạn tập trước.")
	}
	version, refusal := f.trainable(ctx, db, cs)
	if version == nil {
		return false, refusal
	}
	items, err := itemsOf(ctx, db, version.ID)
	if err != nil {
		return false, err
	}
	at := slices.IndexFunc(items, func(it *ent.RoadmapItem) bool { return it.ID == itemID })
	if at < 0 {
		wasAsked, err := wasHomeExercise(ctx, db, cs, itemID, day)
		if err != nil {
			return false, err
		}
		return wasAsked, rest.Refuse("exercise_not_allowed", "Bài tập này không dành cho hôm nay.")
	}
	if items[at].HomeTimesPerDay == nil || !isDayOf(items[at], day) {
		return false, rest.Refuse("exercise_not_allowed", "Bài tập này không dành cho hôm nay.")
	}
	if refusal != nil {
		return true, refusal
	}
	stopped, err := f.limitsOf(ctx, version, items)
	if err != nil {
		return false, err
	}
	if !stopped.allowAtHome(items[at]) || stopped.locked[itemID] {
		return true, rest.Refuse("exercise_not_allowed", "Bài tập này không dành cho hôm nay.")
	}
	done, err := f.doneOn(ctx, db, itemID, day)
	if err != nil {
		return false, err
	}
	if done >= *items[at].HomeTimesPerDay {
		return false, rest.Refuse("already_done", "Bạn đã tập đủ số lần cho hôm nay.")
	}
	return false, nil
}

func isDayOf(item *ent.RoadmapItem, day time.Time) bool {
	return slices.Contains(item.HomeDays, (int(day.Weekday())+6)%7+1)
}

// wasHomeExercise is true for an exercise of an earlier approved roadmap of this treatment.
func wasHomeExercise(ctx context.Context, db *ent.Client, cs *care.Case, itemID uuid.UUID, day time.Time) (bool, error) {
	item, err := db.RoadmapItem.Query().Where(
		roadmapitem.IDEQ(itemID),
		roadmapitem.HasRoadmapVersionWith(
			roadmapversion.EpisodeIDEQ(cs.Episode.ID),
			roadmapversion.StatusIn(roadmapversion.StatusSuperseded, roadmapversion.StatusOutdated, roadmapversion.StatusArchived),
		),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return item.HomeTimesPerDay != nil && isDayOf(item, day), nil
}

func (f *Feature) tellMainDoctor(ctx context.Context, db *ent.Client, cs *care.Case, news care.Notice) error {
	doctor, err := care.MainDoctorID(ctx, db, cs.Episode.ID)
	if err != nil || doctor == 0 {
		return err
	}
	return f.Tell(ctx, db, news, doctor)
}
