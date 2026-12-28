package guidelines

import (
	"context"
	"fmt"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/guidelinepageclaim"
	"preludehealth/backend/ent/guidelinerevision"
	fauth "preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/db"
)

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
