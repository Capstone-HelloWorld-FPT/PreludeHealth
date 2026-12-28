package guidelines

import (
	"context"
	"fmt"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/guidelinepageclaim"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/db"
)

const claimTTL = 30 * time.Minute

type claimsBody struct {
	Claims []ClaimDTO `json:"claims"`
}

type ClaimDTO struct {
	UserID    int64     `json:"user_id"`
	UserName  string    `json:"user_name"`
	FirstPage int       `json:"first_page"`
	LastPage  int       `json:"last_page"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (f *Feature) listClaims(ctx context.Context, _ int64, in *IDInput) (*body[claimsBody], error) {
	claims, err := f.claims(ctx, in.ID)
	return &body[claimsBody]{claimsBody{claims}}, err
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
		return ClaimDTO{c.AccountID, auth.FullName(c.Edges.Account), c.FirstPage, c.LastPage, c.ExpiresAt}
	}), nil
}

type claimInput struct {
	IDInput
	Body struct {
		FirstPage int `json:"first_page" minimum:"1"`
		LastPage  int `json:"last_page" minimum:"1"`
	}
}

func (f *Feature) saveClaim(ctx context.Context, actor int64, in *claimInput) (*body[claimsBody], error) {
	if err := f.claim(ctx, actor, in.ID, in.Body.FirstPage, in.Body.LastPage); err != nil {
		return nil, err
	}
	return f.listClaims(ctx, actor, &in.IDInput)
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
			return invalid("first_page", fmt.Sprintf("Hãy chọn các trang từ 1 đến %d theo đúng thứ tự.", file.PageCount))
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

func (f *Feature) releaseClaim(ctx context.Context, actor, revisionID int64) error {
	_, err := f.DB.GuidelinePageClaim.Delete().
		Where(guidelinepageclaim.RevisionIDEQ(revisionID), guidelinepageclaim.AccountIDEQ(actor)).Exec(ctx)
	return err
}
