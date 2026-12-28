package guidelines

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelinepageclaim"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/platform/rbac"
)

type draftBody struct {
	Revision  RevisionDTO  `json:"revision"`
	Guideline GuidelineDTO `json:"guideline"`
	File      FileDTO      `json:"file"`
	Blocks    []BlockDTO   `json:"blocks"`
	Claims    []ClaimDTO   `json:"claims"`
}

type syncBody struct {
	Blocks         []BlockDTO `json:"blocks"`
	Claims         []ClaimDTO `json:"claims"`
	RevisionStatus string     `json:"revision_status"`
	ReviewNote     *string    `json:"review_note"`
	BlankPages     []int      `json:"blank_pages"`
	ServerTime     time.Time  `json:"server_time" doc:"Send it back as updated_after"`
}

type claimsBody struct {
	Claims []ClaimDTO `json:"claims"`
}

type blankPagesBody struct {
	BlankPages []int `json:"blank_pages" maxItems:"500"`
}

type blockResponse struct {
	Status int
	Body   struct {
		Detail string   `json:"detail,omitempty"`
		Block  BlockDTO `json:"block"`
	}
}

func (f *Feature) registerDrafts(grp *huma.Group) {
	const revision = "/guideline-revisions/{id}"
	add(f, grp, "guideline-revisions-get", http.MethodGet, revision, "Open a revision with its blocks", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, in *IDInput) (*body[draftBody], error) {
			return f.open(ctx, in.ID)
		})
	add(f, grp, "guideline-revisions-discard", http.MethodDelete, revision, "Discard a draft", 204, rbac.GuidelinesImport,
		func(ctx context.Context, actor int64, in *IDInput) (*struct{}, error) {
			return nil, f.discard(ctx, actor, in.ID)
		})
	add(f, grp, "guideline-revisions-clone", http.MethodPost, revision+"/clones", "Start a draft from an earlier revision", 201, rbac.GuidelinesEdit,
		func(ctx context.Context, actor int64, in *IDInput) (*body[revisionBody], error) {
			cloned, err := f.clone(ctx, actor, in.ID)
			if err != nil {
				return nil, err
			}
			return &body[revisionBody]{revisionBody{toRevisionDTO(cloned)}}, nil
		})
	add(f, grp, "guideline-blocks-sync", http.MethodGet, revision+"/blocks", "Fetch blocks changed since a time, and who is working where", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, in *struct {
			IDInput
			UpdatedAfter time.Time `query:"updated_after"`
		}) (*body[syncBody], error) {
			return f.sync(ctx, in.ID, in.UpdatedAfter)
		})
	// A long page range is up to 10 MB of text, sent from a clinic's connection.
	add(f, grp, "guideline-blocks-create", http.MethodPost, revision+"/blocks", "Add whole pages of blocks to a draft", 204, rbac.GuidelinesImport,
		func(ctx context.Context, actor int64, in *struct {
			IDInput
			Body struct {
				Blocks []BlockInput `json:"blocks" minItems:"1" maxItems:"1000"`
			}
		}) (*struct{}, error) {
			for _, block := range in.Body.Blocks {
				if block.Status == "approved" {
					if _, err := f.require(ctx, rbac.GuidelinesEdit); err != nil {
						return nil, err
					}
					break
				}
			}
			return nil, f.addPages(ctx, actor, in.ID, in.Body.Blocks)
		}, func(op *huma.Operation) {
			op.MaxBodyBytes, op.BodyReadTimeout = 10<<20, 5*time.Minute
		})
	add(f, grp, "guideline-blocks-update", http.MethodPatch, "/guideline-blocks/{id}", "Correct or approve a block", 200, rbac.GuidelinesEdit,
		func(ctx context.Context, actor int64, in *struct {
			ID   uuid.UUID `path:"id"`
			Body BlockChange
		}) (*blockResponse, error) {
			block, saved, err := f.updateBlock(ctx, actor, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			resp := &blockResponse{Status: http.StatusOK}
			if !saved {
				resp.Status, resp.Body.Detail = http.StatusConflict, "Someone else has changed this block."
			}
			resp.Body.Block = toBlockDTO(block)
			return resp, nil
		})
	add(f, grp, "guideline-blank-pages-update", http.MethodPut, revision+"/blank-pages", "Mark pages left blank on purpose", 200, rbac.GuidelinesEdit,
		func(ctx context.Context, _ int64, in *struct {
			IDInput
			Body blankPagesBody
		}) (*body[blankPagesBody], error) {
			pages, err := f.setBlankPages(ctx, in.ID, in.Body.BlankPages)
			return &body[blankPagesBody]{blankPagesBody{pages}}, err
		})
	add(f, grp, "guideline-claims-list", http.MethodGet, revision+"/claims", "List who is working on which pages", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, in *IDInput) (*body[claimsBody], error) {
			claims, err := f.claims(ctx, in.ID)
			return &body[claimsBody]{claimsBody{claims}}, err
		})
	add(f, grp, "guideline-claims-save", http.MethodPost, revision+"/claims", "Claim pages to work on", 200, rbac.GuidelinesEdit,
		func(ctx context.Context, actor int64, in *struct {
			IDInput
			Body struct {
				FirstPage int `json:"first_page" minimum:"1"`
				LastPage  int `json:"last_page" minimum:"1"`
			}
		}) (*body[claimsBody], error) {
			if err := f.claim(ctx, actor, in.ID, in.Body.FirstPage, in.Body.LastPage); err != nil {
				return nil, err
			}
			claims, err := f.claims(ctx, in.ID)
			return &body[claimsBody]{claimsBody{claims}}, err
		})
	add(f, grp, "guideline-claims-release", http.MethodDelete, revision+"/claims", "Release your claimed pages", 204, rbac.GuidelinesEdit,
		func(ctx context.Context, actor int64, in *IDInput) (*struct{}, error) {
			_, err := f.DB.GuidelinePageClaim.Delete().
				Where(guidelinepageclaim.RevisionIDEQ(in.ID), guidelinepageclaim.AccountIDEQ(actor)).Exec(ctx)
			return nil, err
		})
}

func (f *Feature) open(ctx context.Context, id int64) (*body[draftBody], error) {
	revision, err := f.DB.GuidelineRevision.Query().Where(guidelinerevision.IDEQ(id)).
		WithGuideline().WithFile().WithCreator().WithSubmitter().WithReviewRequester().WithApprover().
		Only(ctx)
	if err != nil {
		return nil, err
	}
	blocks, err := f.blocks(ctx, id, time.Time{})
	if err != nil {
		return nil, err
	}
	claims, err := f.claims(ctx, id)
	if err != nil {
		return nil, err
	}
	return &body[draftBody]{draftBody{
		toRevisionDTO(revision), toGuidelineDTO(revision.Edges.Guideline), toFileDTO(revision.Edges.File), blocks, claims,
	}}, nil
}

func (f *Feature) sync(ctx context.Context, id int64, since time.Time) (*body[syncBody], error) {
	// In UTC, since the Studio puts it in a URL as it is, where the "+" of an offset would read as a space.
	serverTime := time.Now().UTC()
	revision, err := f.DB.GuidelineRevision.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	blocks, err := f.blocks(ctx, id, since)
	if err != nil {
		return nil, err
	}
	claims, err := f.claims(ctx, id)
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
