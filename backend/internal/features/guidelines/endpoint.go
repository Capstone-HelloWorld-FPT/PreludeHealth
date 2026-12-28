// Package guidelines is the library of Bộ Y tế's guidelines: the decrees, their PDFs, and the drafts that Prelude Studio
// extracts from them and people review.
package guidelines

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerevision"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
	Files   *storage.S3Signer
}

// IDInput is exported because Huma skips unexported embedded structs.
type IDInput struct {
	ID int64 `path:"id"`
}

type body[T any] struct {
	Body T
}

type guidelineBody struct {
	Guideline GuidelineDTO `json:"guideline"`
}

type libraryBody struct {
	Guidelines []DetailsDTO `json:"guidelines"`
}

type detailsBody struct {
	Guideline DetailsDTO         `json:"guideline"`
	Revisions []RevisionProgress `json:"revisions" doc:"Newest first, without discarded ones"`
}

type revisionBody struct {
	Revision RevisionDTO `json:"revision"`
}

// Register adds the slice's endpoints. The PDF's upload and download are plain handlers, since they stream.
func Register(grp *huma.Group, mux *http.ServeMux, authenticator *pauth.Authenticator, f *Feature) {
	mux.HandleFunc("POST /api/guidelines/{id}/revisions", authenticator.Handler(f.upload))
	mux.HandleFunc("GET /api/guideline-files/{id}", authenticator.Handler(f.download))

	add(f, grp, "guidelines-list", http.MethodGet, "/guidelines", "List the guideline library", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, _ *struct{}) (*body[libraryBody], error) {
			rows, err := f.DB.Guideline.Query().
				Order(ent.Desc(guideline.FieldIssuedOn, guideline.FieldID)).All(ctx)
			if err != nil {
				return nil, err
			}
			all, err := f.describe(ctx, rows)
			return &body[libraryBody]{libraryBody{all}}, err
		})
	add(f, grp, "guidelines-create", http.MethodPost, "/guidelines", "Add a guideline", 201, rbac.GuidelinesImport,
		func(ctx context.Context, actor int64, in *body[SaveInput]) (*body[guidelineBody], error) {
			return guidelineResponse(f.create(ctx, actor, in.Body))
		})
	add(f, grp, "guidelines-get", http.MethodGet, "/guidelines/{id}", "Show a guideline and its revisions", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, in *IDInput) (*body[detailsBody], error) {
			return f.show(ctx, in.ID)
		})
	add(f, grp, "guidelines-update", http.MethodPut, "/guidelines/{id}", "Correct a guideline's details", 200, rbac.GuidelinesEdit,
		func(ctx context.Context, actor int64, in *struct {
			IDInput
			Body SaveInput
		}) (*body[guidelineBody], error) {
			return guidelineResponse(f.update(ctx, actor, in.ID, in.Body))
		})
	add(f, grp, "guidelines-delete", http.MethodDelete, "/guidelines/{id}", "Delete a guideline added by mistake", 204, rbac.GuidelinesImport,
		func(ctx context.Context, actor int64, in *IDInput) (*struct{}, error) {
			return nil, f.destroy(ctx, actor, in.ID)
		})
	f.registerDrafts(grp)
	f.registerReviewing(grp)
}

// add registers an operation that needs a permission. Its handler gets the ID of the account that asked.
func add[I, O any](f *Feature, grp *huma.Group, id, method, path, summary string, status int, permission rbac.Permission,
	handle func(ctx context.Context, actor int64, in *I) (*O, error), options ...func(*huma.Operation),
) {
	op := huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Tags: []string{"Guidelines"}, DefaultStatus: status}
	for _, option := range options {
		option(&op)
	}
	huma.Register(grp, op, func(ctx context.Context, in *I) (*O, error) {
		actor, err := f.require(ctx, permission)
		if err != nil {
			return nil, httpError(ctx, err)
		}
		out, err := handle(ctx, actor, in)
		if err != nil {
			return nil, httpError(ctx, err)
		}
		return out, nil
	})
}

func (f *Feature) require(ctx context.Context, anyOf ...rbac.Permission) (int64, error) {
	p, _ := pauth.FromContext(ctx)
	return p.Account.ID, f.Checker.RequireAny(ctx, p.Account, anyOf...)
}

func guidelineResponse(g *ent.Guideline, err error) (*body[guidelineBody], error) {
	if err != nil {
		return nil, err
	}
	return &body[guidelineBody]{guidelineBody{toGuidelineDTO(g)}}, nil
}

func (f *Feature) show(ctx context.Context, id int64) (*body[detailsBody], error) {
	g, err := f.DB.Guideline.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	described, err := f.describe(ctx, []*ent.Guideline{g})
	if err != nil {
		return nil, err
	}
	revisions, err := f.DB.GuidelineRevision.Query().
		Where(guidelinerevision.GuidelineIDEQ(id), guidelinerevision.StatusNEQ(guidelinerevision.StatusDiscarded)).
		WithCreator().WithSubmitter().WithReviewRequester().WithApprover().
		Order(ent.Desc(guidelinerevision.FieldNumber)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	progress := toDTOs(revisions, func(r *ent.GuidelineRevision) RevisionProgress {
		return RevisionProgress{RevisionDTO: toRevisionDTO(r)}
	})
	for i, revision := range revisions {
		chunks := f.DB.GuidelineChunk.Query().Where(guidelinechunk.RevisionIDEQ(revision.ID))
		if progress[i].Chunks, err = chunks.Clone().Count(ctx); err != nil {
			return nil, err
		}
		if progress[i].EmbeddedChunks, err = chunks.Where(guidelinechunk.EmbeddingModelNotNil()).Count(ctx); err != nil {
			return nil, err
		}
	}
	return &body[detailsBody]{detailsBody{described[0], progress}}, nil
}
