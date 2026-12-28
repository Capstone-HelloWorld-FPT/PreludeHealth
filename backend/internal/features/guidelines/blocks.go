package guidelines

import (
	"context"
	"fmt"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelineblockedit"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/platform/db"
)

type BlockInput struct {
	ID                uuid.UUID  `json:"id"`
	Page              int        `json:"page" minimum:"1"`
	Position          int        `json:"position" minimum:"0"`
	Kind              string     `json:"kind" enum:"title,text,list,table,image,equation,index"`
	BBox              [4]float64 `json:"bbox"`
	RawMarkdown       string     `json:"raw_markdown" maxLength:"200000" doc:"Empty for a picture without words"`
	Markdown          string     `json:"markdown" maxLength:"200000"`
	Status            string     `json:"status" enum:"pending,approved,excluded"`
	ContinuesPrevious *bool      `json:"continues_previous,omitempty" nullable:"true"`
}

// addPages adds whole pages. A page is extracted once per draft: sending the same blocks again changes nothing, and
// another extraction of it is refused rather than mixed in.
func (f *Feature) addPages(ctx context.Context, actor, revisionID int64, blocks []BlockInput) error {
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		revision, err := tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(revisionID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if err := requireDraft(revision); err != nil {
			return err
		}
		file, err := tx.GuidelineFile.Get(ctx, revision.GuidelineFileID)
		if err != nil {
			return err
		}
		sent := make(map[uuid.UUID]bool, len(blocks))
		pages := make([]int, len(blocks))
		for i, block := range blocks {
			if block.Page > file.PageCount {
				return invalid("blocks", fmt.Sprintf("The PDF has only %d pages.", file.PageCount))
			}
			if block.Status == "approved" && strings.TrimSpace(block.Markdown) == "" {
				return invalid("blocks", emptyApproval)
			}
			sent[block.ID], pages[i] = true, block.Page
		}

		present, err := tx.GuidelineBlock.Query().
			Where(guidelineblock.RevisionIDEQ(revision.ID), guidelineblock.PageIn(pages...)).
			Select(guidelineblock.FieldID, guidelineblock.FieldPage).
			All(ctx)
		if err != nil {
			return err
		}
		known := make(map[uuid.UUID]bool, len(present))
		for _, block := range present {
			if !sent[block.ID] {
				return huma.Error409Conflict(fmt.Sprintf("Page %d is already in this draft.", block.Page))
			}
			known[block.ID] = true
		}

		now := time.Now()
		var rows []*ent.GuidelineBlockCreate
		for _, block := range blocks {
			if known[block.ID] {
				continue
			}
			markdown := NormalizeText(block.Markdown)
			row := tx.GuidelineBlock.Create().
				SetID(block.ID).
				SetRevisionID(revision.ID).
				SetPage(block.Page).
				SetPosition(block.Position).
				SetKind(guidelineblock.Kind(block.Kind)).
				SetBbox(block.BBox).
				SetRawMarkdown(block.RawMarkdown).
				SetMarkdown(markdown).
				SetStatus(guidelineblock.Status(block.Status)).
				SetNillableContinuesPrevious(block.ContinuesPrevious)
			if markdown != NormalizeText(block.RawMarkdown) {
				row.SetEditedBy(actor)
			}
			if block.Status != "pending" {
				row.SetReviewedBy(actor).SetReviewedAt(now)
			}
			rows = append(rows, row)
		}
		return tx.GuidelineBlock.CreateBulk(rows...).Exec(ctx)
	})
	if sqlgraph.IsUniqueConstraintError(err) {
		// Blocks keep their IDs for good, so these were sent to another draft before.
		return huma.Error409Conflict("These blocks already belong to another draft.")
	}
	return err
}

type BlockChange struct {
	LockVersion int     `json:"lock_version" minimum:"1" doc:"The version this change was made to"`
	Markdown    *string `json:"markdown,omitempty" maxLength:"200000"`
	Status      *string `json:"status,omitempty" enum:"pending,approved,excluded"`
	StitchMode  *string `json:"stitch_mode,omitempty" enum:"auto,merge,split" doc:"Whether the block continues the one before it"`
}

// updateBlock saves a change made to the version the person was looking at, and reports false with the block as it
// stands when someone else changed it first. New text needs approving again.
func (f *Feature) updateBlock(ctx context.Context, actor int64, id uuid.UUID, change BlockChange) (block *ent.GuidelineBlock, saved bool, err error) {
	block, err = db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.GuidelineBlock, error) {
		revision, err := tx.GuidelineRevision.Query().
			Where(guidelinerevision.HasBlocksWith(guidelineblock.IDEQ(id))).ForShare().Only(ctx)
		if err != nil {
			return nil, err
		}
		if err := requireDraft(revision); err != nil {
			return nil, err
		}
		block, err := tx.GuidelineBlock.Query().Where(guidelineblock.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil || block.LockVersion != change.LockVersion {
			return block, err
		}
		saved = true

		markdown := block.Markdown
		if change.Markdown != nil {
			markdown = NormalizeText(*change.Markdown)
		}
		edited := markdown != block.Markdown
		status := block.Status
		if change.Status != nil {
			status = guidelineblock.Status(*change.Status)
		} else if edited && status == guidelineblock.StatusApproved {
			status = guidelineblock.StatusPending
		}
		continues := block.ContinuesPrevious
		if change.StitchMode != nil {
			continues = nil
			if *change.StitchMode != "auto" {
				merge := *change.StitchMode == "merge"
				continues = &merge
			}
		}
		stitched := (continues == nil) != (block.ContinuesPrevious == nil) ||
			(continues != nil && *continues != *block.ContinuesPrevious)
		if !edited && status == block.Status && !stitched {
			return block, nil
		}
		if status == guidelineblock.StatusApproved && markdown == "" {
			return nil, invalid("status", emptyApproval)
		}

		if err := tx.GuidelineBlockEdit.Create().
			SetBlockID(block.ID).
			SetActorID(actor).
			SetLockVersion(block.LockVersion + 1).
			SetMarkdownBefore(block.Markdown).
			SetMarkdownAfter(markdown).
			SetStatusBefore(guidelineblockedit.StatusBefore(block.Status)).
			SetStatusAfter(guidelineblockedit.StatusAfter(status)).
			Exec(ctx); err != nil {
			return nil, err
		}
		update := block.Update().SetMarkdown(markdown).SetStatus(status).AddLockVersion(1)
		if edited || stitched {
			update.SetEditedBy(actor)
		}
		if continues == nil {
			update.ClearContinuesPrevious()
		} else {
			update.SetContinuesPrevious(*continues)
		}
		if status == guidelineblock.StatusPending {
			update.ClearReviewedBy().ClearReviewedAt()
		} else {
			update.SetReviewedBy(actor).SetReviewedAt(time.Now())
		}
		return update.Save(ctx)
	})
	return block, saved, err
}
