package guidelines

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelinefile"
	"preludehealth/backend/ent/guidelinepageclaim"
	"preludehealth/backend/ent/guidelinerevision"
	fauth "preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
)

// The shared draft of a guideline is started from the Studio with a PDF, filled with the blocks extracted from it, then
// corrected and approved block by block. Every step may be sent again after a lost connection, and none overwrites what
// someone else has done since. Each locks the guideline first, then its revision, then a block.

const (
	emptyApproval = "An empty block can't be approved. Exclude it instead."
	claimTTL      = 30 * time.Minute
)

type newDraft struct {
	importKey     uuid.UUID
	engine        string
	engineVersion *string
	sha256        string
	fileName      string
	sizeBytes     int64
	pageCount     int
}

func (f *Feature) startDraft(ctx context.Context, actor, guidelineID int64, draft newDraft) (*ent.GuidelineRevision, error) {
	return db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.GuidelineRevision, error) {
		g, err := tx.Guideline.Query().Where(guideline.IDEQ(guidelineID)).ForUpdate().Only(ctx)
		if err != nil {
			return nil, err
		}
		sent, err := tx.GuidelineRevision.Query().Where(guidelinerevision.ImportKeyEQ(draft.importKey)).Only(ctx)
		if err == nil {
			if sent.GuidelineID != g.ID || sent.Status != guidelinerevision.StatusDraft {
				return nil, huma.Error409Conflict("This import has already been used.")
			}
			return sent, nil
		} else if !ent.IsNotFound(err) {
			return nil, err
		}

		number, err := nextNumber(ctx, tx, g)
		if err != nil {
			return nil, err
		}
		file, err := findOrCreateFile(ctx, tx, actor, g, draft)
		if err != nil {
			return nil, err
		}
		revision, err := tx.GuidelineRevision.Create().
			SetGuidelineID(g.ID).
			SetGuidelineFileID(file.ID).
			SetNumber(number).
			SetImportKey(draft.importKey).
			SetEngine(draft.engine).
			SetNillableEngineVersion(draft.engineVersion).
			SetCreatedBy(actor).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		return revision, audit.By(actor, "guideline.draft_started").On("guideline_revision", revision.ID).Record(ctx, tx.Client())
	})
}

// nextNumber refuses a second open revision. Call it with the guideline locked.
func nextNumber(ctx context.Context, tx *ent.Tx, g *ent.Guideline) (int, error) {
	revisions, err := tx.GuidelineRevision.Query().Where(guidelinerevision.GuidelineIDEQ(g.ID)).All(ctx)
	if err != nil {
		return 0, err
	}
	last := 0
	for _, revision := range revisions {
		switch revision.Status {
		case guidelinerevision.StatusDraft, guidelinerevision.StatusInReview, guidelinerevision.StatusApproved:
			return 0, huma.Error409Conflict(g.DocumentNumber + " already has an open revision. Open it instead.")
		}
		last = max(last, revision.Number)
	}
	return last + 1, nil
}

func findOrCreateFile(ctx context.Context, tx *ent.Tx, actor int64, g *ent.Guideline, draft newDraft) (*ent.GuidelineFile, error) {
	file, err := tx.GuidelineFile.Query().Where(guidelinefile.Sha256EQ(draft.sha256)).WithGuideline().Only(ctx)
	if err == nil {
		if file.GuidelineID != g.ID {
			return nil, invalid("file", fmt.Sprintf("This PDF already belongs to %s.", file.Edges.Guideline.DocumentNumber))
		}
		return file, nil
	}
	if !ent.IsNotFound(err) {
		return nil, err
	}
	return tx.GuidelineFile.Create().
		SetGuidelineID(g.ID).
		SetSha256(draft.sha256).
		SetOriginalName(draft.fileName).
		SetSizeBytes(draft.sizeBytes).
		SetPageCount(draft.pageCount).
		SetUploadedBy(actor).
		Save(ctx)
}

func (f *Feature) discard(ctx context.Context, actor, revisionID int64) error {
	return db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		revision, err := tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(revisionID)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		if err := requireDraft(revision); err != nil {
			return err
		}
		if err := revision.Update().SetStatus(guidelinerevision.StatusDiscarded).Exec(ctx); err != nil {
			return err
		}
		if _, err := tx.GuidelinePageClaim.Delete().Where(guidelinepageclaim.RevisionIDEQ(revision.ID)).Exec(ctx); err != nil {
			return err
		}
		return audit.By(actor, "guideline.draft_discarded").On("guideline_revision", revision.ID).Record(ctx, tx.Client())
	})
}

// setBlankPages records pages left blank on purpose, so that the outline's checks don't report them as missing.
func (f *Feature) setBlankPages(ctx context.Context, revisionID int64, pages []int) ([]int, error) {
	pages = append([]int{}, pages...)
	slices.Sort(pages)
	pages = slices.Compact(pages)
	return pages, db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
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
		if len(pages) > 0 && (pages[0] < 1 || pages[len(pages)-1] > file.PageCount) {
			return invalid("blank_pages", fmt.Sprintf("Pages must be between 1 and %d.", file.PageCount))
		}
		return revision.Update().SetBlankPages(pages).Exec(ctx)
	})
}

// clone makes a new draft from a published or archived revision, with its PDF and blocks, so that a correction doesn't
// need the text extracted again.
func (f *Feature) clone(ctx context.Context, actor, revisionID int64) (*ent.GuidelineRevision, error) {
	return db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.GuidelineRevision, error) {
		g, err := tx.Guideline.Query().
			Where(guideline.HasRevisionsWith(guidelinerevision.IDEQ(revisionID))).ForUpdate().Only(ctx)
		if err != nil {
			return nil, err
		}
		source, err := tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(revisionID)).ForShare().Only(ctx)
		if err != nil {
			return nil, err
		}
		if source.Status != guidelinerevision.StatusPublished && source.Status != guidelinerevision.StatusArchived {
			return nil, huma.Error409Conflict("Only a published or archived revision can become a new draft.")
		}
		number, err := nextNumber(ctx, tx, g)
		if err != nil {
			return nil, err
		}
		created, err := tx.GuidelineRevision.Create().
			SetGuidelineID(g.ID).
			SetGuidelineFileID(source.GuidelineFileID).
			SetNumber(number).
			SetImportKey(uuid.New()).
			SetEngine(source.Engine).
			SetNillableEngineVersion(source.EngineVersion).
			SetBlankPages(source.BlankPages).
			SetCreatedBy(actor).
			Save(ctx)
		if err != nil {
			return nil, err
		}
		blocks, err := source.QueryBlocks().
			Order(ent.Asc(guidelineblock.FieldPage, guidelineblock.FieldPosition)).
			All(ctx)
		if err != nil {
			return nil, err
		}
		rows := make([]*ent.GuidelineBlockCreate, len(blocks))
		for i, b := range blocks {
			rows[i] = tx.GuidelineBlock.Create().
				SetID(uuid.New()).
				SetRevisionID(created.ID).
				SetPage(b.Page).
				SetPosition(b.Position).
				SetKind(b.Kind).
				SetBbox(b.Bbox).
				SetRawMarkdown(b.RawMarkdown).
				SetMarkdown(b.Markdown).
				SetStatus(b.Status).
				SetNillableContinuesPrevious(b.ContinuesPrevious).
				SetLockVersion(1).
				SetNillableEditedBy(b.EditedBy).
				SetNillableReviewedBy(b.ReviewedBy).
				SetNillableReviewedAt(b.ReviewedAt)
		}
		for len(rows) > 0 {
			batch := rows[:min(500, len(rows))]
			if err := tx.GuidelineBlock.CreateBulk(batch...).Exec(ctx); err != nil {
				return nil, err
			}
			rows = rows[len(batch):]
		}
		return created, audit.By(actor, "guideline.draft_cloned").On("guideline_revision", created.ID).
			With(map[string]any{"from": source.ID}).Record(ctx, tx.Client())
	})
}

func requireDraft(revision *ent.GuidelineRevision) error {
	if revision.Status != guidelinerevision.StatusDraft {
		return huma.Error409Conflict("This draft is closed. Reload the list of guidelines.")
	}
	return nil
}

// claims lists who is working on which pages.
func (f *Feature) claims(ctx context.Context, revisionID int64) ([]ClaimDTO, error) {
	rows, err := f.DB.GuidelinePageClaim.Query().
		Where(guidelinepageclaim.RevisionIDEQ(revisionID), guidelinepageclaim.ExpiresAtGT(time.Now())).
		Order(ent.Asc(guidelinepageclaim.FieldFirstPage, guidelinepageclaim.FieldAccountID)).
		WithAccount(func(q *ent.AccountQuery) {
			q.Select(account.FieldFirstName, account.FieldMiddleName, account.FieldLastName)
		}).
		All(ctx)
	if err != nil {
		return nil, err
	}
	return toDTOs(rows, func(c *ent.GuidelinePageClaim) ClaimDTO {
		return ClaimDTO{c.AccountID, fauth.FullName(c.Edges.Account), c.FirstPage, c.LastPage, c.ExpiresAt}
	}), nil
}

// claim takes a range of pages, or moves and renews the one the person already has.
func (f *Feature) claim(ctx context.Context, actor, revisionID int64, first, last int) error {
	return db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		revision, err := tx.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(revisionID)).ForShare().Only(ctx)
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
		if last < first || last > file.PageCount {
			return invalid("first_page", fmt.Sprintf("Choose pages between 1 and %d, in order.", file.PageCount))
		}
		return tx.GuidelinePageClaim.Create().
			SetRevisionID(revisionID).
			SetAccountID(actor).
			SetFirstPage(first).
			SetLastPage(last).
			SetExpiresAt(time.Now().Add(claimTTL)).
			OnConflictColumns(guidelinepageclaim.FieldRevisionID, guidelinepageclaim.FieldAccountID).
			Update(func(u *ent.GuidelinePageClaimUpsert) {
				u.UpdateFirstPage().UpdateLastPage().UpdateExpiresAt().UpdateUpdatedAt()
			}).
			Exec(ctx)
	})
}
