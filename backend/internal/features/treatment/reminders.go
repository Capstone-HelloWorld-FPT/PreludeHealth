package treatment

import (
	"context"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/proposal"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// Remind reminds the main doctor of drafts and proposals that wait too long, and the second time also everybody who
// may see all roadmaps.
func (f *Feature) Remind(ctx context.Context) error {
	drafts, err := f.DB.RoadmapVersion.Query().
		Where(roadmapversion.StatusEQ(roadmapversion.StatusDraft), roadmapversion.RemindersSentLT(2)).All(ctx)
	if err != nil {
		return err
	}
	for _, draft := range drafts {
		due, err := f.RemindersDue(ctx, waitingSince(draft))
		if err != nil {
			return err
		}
		if due <= draft.RemindersSent {
			continue
		}
		err = f.InTx(ctx, func(db *ent.Client) error {
			// Skip one that was decided, or that another server reminded of, in the meantime.
			waiting, err := db.RoadmapVersion.Update().Where(
				roadmapversion.IDEQ(draft.ID), roadmapversion.StatusEQ(roadmapversion.StatusDraft), roadmapversion.RemindersSentLT(due),
			).SetRemindersSent(due).Save(ctx)
			if err != nil || waiting == 0 {
				return err
			}
			return f.tellItWaits(ctx, db, draft.EpisodeID, due, care.Notice{
				Type: "roadmap.draft_waiting", Title: "Bản nháp lộ trình đang chờ",
				Body: "Có bản nháp lộ trình chờ duyệt quá hạn. Mở ứng dụng để xử lý.",
			})
		})
		if err != nil {
			return err
		}
	}

	proposals, err := f.DB.Proposal.Query().Where(proposal.StatusEQ(proposal.StatusPending), proposal.RemindersSentLT(2)).All(ctx)
	if err != nil {
		return err
	}
	for _, sent := range proposals {
		due, err := f.RemindersDue(ctx, sent.CreatedAt)
		if err != nil {
			return err
		}
		if due <= sent.RemindersSent {
			continue
		}
		err = f.InTx(ctx, func(db *ent.Client) error {
			waiting, err := db.Proposal.Update().Where(
				proposal.IDEQ(sent.ID), proposal.StatusEQ(proposal.StatusPending), proposal.RemindersSentLT(due),
			).SetRemindersSent(due).Save(ctx)
			if err != nil || waiting == 0 {
				return err
			}
			return f.tellItWaits(ctx, db, sent.EpisodeID, due, care.Notice{
				Type: "proposal.waiting", Title: "Đề nghị đang chờ",
				Body: "Có đề nghị của KTV chờ trả lời quá hạn. Mở ứng dụng để xử lý.",
			})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *Feature) tellItWaits(ctx context.Context, db *ent.Client, episodeID uuid.UUID, reminder int, n care.Notice) error {
	doctor, err := care.MainDoctorID(ctx, db, episodeID)
	if err != nil {
		return err
	}
	told := []int64{doctor}
	if reminder == 2 {
		holders, err := f.HolderIDs(ctx, db, rbac.RoadmapsViewAll)
		if err != nil {
			return err
		}
		told = append(told, holders...)
	}
	return f.Tell(ctx, db, n, told...)
}
