package guidelines

import (
	"context"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinepageclaim"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/features/guidelines/outline"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
)

// A draft is submitted from the Studio, which freezes its blocks, then approved on the web, which cuts it into chunks,
// and published, which embeds the chunks (see Publisher) and swaps them in for the guideline's previous revision.

type outlineBody struct {
	outline.Outline
	PendingBlocks int   `json:"pending_blocks"`
	MissingPages  int   `json:"missing_pages"`
	PageCount     int   `json:"page_count"`
	BlankPages    []int `json:"blank_pages"`
}

func (f *Feature) showOutline(ctx context.Context, _ int64, in *IDInput) (*body[outlineBody], error) {
	revision, err := f.DB.GuidelineRevision.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	built, err := outlineOf(ctx, f.DB, revision)
	if err != nil {
		return nil, err
	}
	stats := built.Report.Stats
	return &body[outlineBody]{outlineBody{
		built, stats.PendingBlocks, stats.MissingPages, stats.PageCount, revision.BlankPages,
	}}, nil
}

// transition changes a revision's state and records who did it. It locks the guideline before the revision, so that only
// one revision of a guideline changes state at a time.
func (f *Feature) transition(ctx context.Context, actor, id int64, action string,
	step func(tx *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error),
) error {
	return db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		revision, err := lockRevision(ctx, tx, id)
		if err != nil {
			return err
		}
		change, err := step(tx, revision)
		if err != nil {
			return err
		}
		if err := change.Exec(ctx); err != nil {
			return err
		}
		return audit.By(actor, action).On("guideline_revision", id).Record(ctx, tx.Client())
	})
}

func lockRevision(ctx context.Context, tx *ent.Tx, id int64) (*ent.GuidelineRevision, error) {
	if _, err := tx.Guideline.Query().
		Where(guideline.HasRevisionsWith(guidelinerevision.IDEQ(id))).ForUpdate().Only(ctx); err != nil {
		return nil, err
	}
	return tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(id)).ForUpdate().Only(ctx)
}

func outlineOf(ctx context.Context, client *ent.Client, revision *ent.GuidelineRevision) (outline.Outline, error) {
	file, err := client.GuidelineFile.Get(ctx, revision.GuidelineFileID)
	if err != nil {
		return outline.Outline{}, err
	}
	blocks, err := client.GuidelineBlock.Query().
		Where(guidelineblock.RevisionIDEQ(revision.ID)).
		Order(ent.Asc(guidelineblock.FieldPage, guidelineblock.FieldPosition)).
		All(ctx)
	if err != nil {
		return outline.Outline{}, err
	}
	return outline.Build(blocks, file.PageCount, revision.BlankPages), nil
}

// completeOutline refuses a draft with pages missing or text that search would lose.
func completeOutline(ctx context.Context, tx *ent.Tx, revision *ent.GuidelineRevision) (outline.Outline, error) {
	built, err := outlineOf(ctx, tx.Client(), revision)
	if err == nil && !built.Report.CanSubmit {
		err = huma.Error409Conflict(built.Report.BlockingErrors[0].Message)
	}
	return built, err
}

func (f *Feature) submit(ctx context.Context, actor, id int64) error {
	return f.transition(ctx, actor, id, "guideline.submitted",
		func(tx *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusDraft {
				return nil, huma.Error409Conflict("Chỉ bản nháp đang mở mới có thể gửi duyệt.")
			}
			if _, err := completeOutline(ctx, tx, revision); err != nil {
				return nil, err
			}
			if _, err := tx.GuidelinePageClaim.Delete().Where(guidelinepageclaim.RevisionIDEQ(id)).Exec(ctx); err != nil {
				return nil, err
			}
			return revision.Update().
				SetStatus(guidelinerevision.StatusInReview).
				SetSubmittedBy(actor).SetSubmittedAt(time.Now()).
				ClearReviewNote(), nil
		})
}

func (f *Feature) withdraw(ctx context.Context, actor, id int64) error {
	return f.transition(ctx, actor, id, "guideline.submission_withdrawn",
		func(_ *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusInReview {
				return nil, huma.Error409Conflict("Chỉ bản sửa đổi đang chờ duyệt mới có thể rút lại.")
			}
			return revision.Update().SetStatus(guidelinerevision.StatusDraft).ClearSubmittedBy().ClearSubmittedAt(), nil
		})
}

type changesInput struct {
	IDInput
	Body struct {
		Note string `json:"note" minLength:"5" maxLength:"2000"`
	}
}

func (f *Feature) requestChanges(ctx context.Context, actor int64, in *changesInput) (*struct{}, error) {
	note := strings.TrimSpace(in.Body.Note)
	if note == "" {
		return nil, invalid("note", "Hãy ghi rõ những nội dung cần sửa.")
	}
	return nil, f.transition(ctx, actor, in.ID, "guideline.changes_requested",
		func(_ *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusInReview {
				return nil, huma.Error409Conflict("Chỉ bản sửa đổi đang chờ duyệt mới có thể trả lại yêu cầu sửa.")
			}
			return revision.Update().
				SetStatus(guidelinerevision.StatusDraft).
				SetReviewNote(note).SetReviewRequestedBy(actor).SetReviewRequestedAt(time.Now()), nil
		})
}

func (f *Feature) approve(ctx context.Context, actor, id int64) error {
	return f.transition(ctx, actor, id, "guideline.approved",
		func(tx *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusInReview {
				return nil, huma.Error409Conflict("Bản sửa đổi này không ở trạng thái chờ duyệt. Hãy tải lại trang.")
			}
			built, err := completeOutline(ctx, tx, revision)
			if err != nil {
				return nil, err
			}
			rows := make([]*ent.GuidelineChunkCreate, len(built.Chunks))
			for i, chunk := range built.Chunks {
				rows[i] = tx.GuidelineChunk.Create().
					SetRevisionID(id).
					SetPosition(i).
					SetHeading(chunk.Heading).
					SetContent(chunk.Content).
					SetFirstPage(chunk.FirstPage).
					SetLastPage(chunk.LastPage).
					SetSourceBlockIds(chunk.SourceBlockIDs)
			}
			for len(rows) > 0 { // PostgreSQL takes at most 65,535 values in one statement.
				batch := rows[:min(500, len(rows))]
				if err := tx.GuidelineChunk.CreateBulk(batch...).Exec(ctx); err != nil {
					return nil, err
				}
				rows = rows[len(batch):]
			}
			return revision.Update().
				SetStatus(guidelinerevision.StatusApproved).
				SetApprovedBy(actor).SetApprovedAt(time.Now()).
				ClearReviewNote(), nil
		})
}

// reopen goes back to a draft, to correct something. Its chunks will be made again.
func (f *Feature) reopen(ctx context.Context, actor, id int64) error {
	return f.transition(ctx, actor, id, "guideline.reopened",
		func(tx *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusApproved {
				return nil, huma.Error409Conflict("Chỉ bản sửa đổi đã duyệt mới có thể mở lại thành bản nháp. Hãy tải lại trang.")
			}
			if revision.PublishRequestedAt != nil {
				return nil, huma.Error409Conflict("Bản sửa đổi này đang được ban hành.")
			}
			if _, err := tx.GuidelineChunk.Delete().Where(guidelinechunk.RevisionIDEQ(id)).Exec(ctx); err != nil {
				return nil, err
			}
			return revision.Update().
				SetStatus(guidelinerevision.StatusDraft).
				ClearApprovedBy().ClearApprovedAt().
				ClearPublishError().
				ClearReviewNote().ClearReviewRequestedBy().ClearReviewRequestedAt(), nil
		})
}

// requestPublication asks the Publisher for an approved revision, or for an archived one to go back to.
func (f *Feature) requestPublication(ctx context.Context, actor, id int64) error {
	return f.transition(ctx, actor, id, "guideline.publication_requested",
		func(_ *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusApproved && revision.Status != guidelinerevision.StatusArchived {
				return nil, huma.Error409Conflict("Chỉ bản sửa đổi đã duyệt hoặc đã lưu trữ mới có thể ban hành.")
			}
			return revision.Update().SetPublishRequestedAt(time.Now()).SetPublishedBy(actor).ClearPublishError(), nil
		})
}

// archive takes the guideline out of search. Nothing is deleted, so the revision can be published again.
func (f *Feature) archive(ctx context.Context, actor, id int64) error {
	err := f.transition(ctx, actor, id, "guideline.archived",
		func(_ *ent.Tx, revision *ent.GuidelineRevision) (*ent.GuidelineRevisionUpdateOne, error) {
			if revision.Status != guidelinerevision.StatusPublished {
				return nil, huma.Error409Conflict("Bản sửa đổi này chưa được ban hành. Hãy tải lại trang.")
			}
			return revision.Update().SetStatus(guidelinerevision.StatusArchived), nil
		})
	if err == nil && f.OnChange != nil {
		f.OnChange(ctx)
	}
	return err
}
