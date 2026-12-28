package guidelines

import (
	"context"
	"fmt"
	"net/http"
	"slices"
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
	"preludehealth/backend/internal/platform/rbac"
)

const emptyApproval = "An empty block can't be approved. Exclude it instead."

type BlockDTO struct {
	ID                uuid.UUID  `json:"id"`
	RevisionID        int64      `json:"revision_id"`
	Page              int        `json:"page"`
	Position          int        `json:"position"`
	Kind              string     `json:"kind"`
	BBox              [4]float64 `json:"bbox" doc:"[x1, y1, x2, y2], as fractions of the page"`
	RawMarkdown       string     `json:"raw_markdown" doc:"What the extractor read"`
	Markdown          string     `json:"markdown"`
	Status            string     `json:"status" enum:"pending,approved,excluded"`
	ContinuesPrevious *bool      `json:"continues_previous" doc:"Null lets the outline decide"`
	LockVersion       int        `json:"lock_version"`
	EditedBy          *int64     `json:"edited_by"`
	ReviewedBy        *int64     `json:"reviewed_by"`
	ReviewedAt        *time.Time `json:"reviewed_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func toBlockDTO(b *ent.GuidelineBlock) BlockDTO {
	return BlockDTO{
		ID:                b.ID,
		RevisionID:        b.RevisionID,
		Page:              b.Page,
		Position:          b.Position,
		Kind:              string(b.Kind),
		BBox:              b.Bbox,
		RawMarkdown:       b.RawMarkdown,
		Markdown:          b.Markdown,
		Status:            string(b.Status),
		ContinuesPrevious: b.ContinuesPrevious,
		LockVersion:       b.LockVersion,
		EditedBy:          b.EditedBy,
		ReviewedBy:        b.ReviewedBy,
		ReviewedAt:        b.ReviewedAt,
		UpdatedAt:         b.UpdatedAt,
	}
}

type syncInput struct {
	IDInput
	UpdatedAfter time.Time `query:"updated_after"`
}

type syncBody struct {
	Blocks         []BlockDTO `json:"blocks"`
	Claims         []ClaimDTO `json:"claims"`
	RevisionStatus string     `json:"revision_status"`
	ReviewNote     *string    `json:"review_note"`
	BlankPages     []int      `json:"blank_pages"`
	ServerTime     time.Time  `json:"server_time" doc:"Send it back as updated_after"`
}

func (f *Feature) sync(ctx context.Context, _ int64, in *syncInput) (*body[syncBody], error) {
	// In UTC, since the Studio puts it in a URL as it is, where the "+" of an offset would read as a space.
	serverTime := time.Now().UTC()
	revision, err := f.DB.GuidelineRevision.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	blocks, err := f.blocks(ctx, in.ID, in.UpdatedAfter)
	if err != nil {
		return nil, err
	}
	claims, err := f.claims(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	return &body[syncBody]{syncBody{blocks, claims, string(revision.Status), revision.ReviewNote, revision.BlankPages, serverTime}}, nil
}

func (f *Feature) blocks(ctx context.Context, revisionID int64, since time.Time) ([]BlockDTO, error) {
	query := f.DB.GuidelineBlock.Query().
		Where(guidelineblock.RevisionIDEQ(revisionID)).
		Order(ent.Asc(guidelineblock.FieldPage, guidelineblock.FieldPosition))
	if !since.IsZero() {
		query.Where(guidelineblock.UpdatedAtGT(since))
	}
	rows, err := query.All(ctx)
	return toDTOs(rows, toBlockDTO), err
}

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

type blocksInput struct {
	IDInput
	Body struct {
		Blocks []BlockInput `json:"blocks" minItems:"1" maxItems:"1000"`
	}
}

// addPages adds whole pages. A page is extracted once per draft: sending the same blocks again changes nothing, and
// another extraction of it is refused rather than mixed in.
func (f *Feature) addPages(ctx context.Context, actor int64, in *blocksInput) (*struct{}, error) {
	blocks := in.Body.Blocks
	if slices.ContainsFunc(blocks, func(b BlockInput) bool { return b.Status == "approved" }) {
		if _, err := f.require(ctx, rbac.GuidelinesEdit); err != nil {
			return nil, err
		}
	}
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		revision, err := tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(in.ID)).ForUpdate().Only(ctx)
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
		return nil, huma.Error409Conflict("These blocks already belong to another draft.")
	}
	return nil, err
}

type BlockChange struct {
	LockVersion int     `json:"lock_version" minimum:"1" doc:"The version this change was made to"`
	Markdown    *string `json:"markdown,omitempty" maxLength:"200000"`
	Status      *string `json:"status,omitempty" enum:"pending,approved,excluded"`
	StitchMode  *string `json:"stitch_mode,omitempty" enum:"auto,merge,split" doc:"Whether the block continues the one before it"`
}

type blockInput struct {
	ID   uuid.UUID `path:"id"`
	Body BlockChange
}

type blockResponse struct {
	Status int
	Body   struct {
		Detail string   `json:"detail,omitempty"`
		Block  BlockDTO `json:"block"`
	}
}

func (f *Feature) updateBlock(ctx context.Context, actor int64, in *blockInput) (*blockResponse, error) {
	block, saved, err := f.changeBlock(ctx, actor, in.ID, in.Body)
	if err != nil {
		return nil, err
	}
	resp := &blockResponse{Status: http.StatusOK}
	if !saved {
		resp.Status, resp.Body.Detail = http.StatusConflict, "Someone else has changed this block."
	}
	resp.Body.Block = toBlockDTO(block)
	return resp, nil
}

// changeBlock saves a change made to the version the person was looking at, and reports false with the block as it
// stands when someone else changed it first. New text needs approving again.
func (f *Feature) changeBlock(ctx context.Context, actor int64, id uuid.UUID, change BlockChange) (block *ent.GuidelineBlock, saved bool, err error) {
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
