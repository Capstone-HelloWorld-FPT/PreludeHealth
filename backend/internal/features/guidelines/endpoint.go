// Package guidelines is the library of Bộ Y tế's guidelines: the decrees, their PDFs, and the drafts that Prelude Studio
// extracts from them and people review.
package guidelines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
	Files   *storage.S3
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
func (f *Feature) Register(grp *huma.Group, mux *http.ServeMux, authenticator *pauth.Authenticator) {
	mux.HandleFunc("POST /api/guidelines/{id}/revisions", authenticator.Handler(f.upload))
	mux.HandleFunc("GET /api/guideline-files/{id}", authenticator.Handler(f.download))

	add(f, grp, "guidelines-list", http.MethodGet, "/guidelines", "List the guideline library", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, _ *struct{}) (*body[libraryBody], error) {
			today := Today()
			rows, err := withLibraryEdges(f.DB.Guideline.Query(), today).
				Order(ent.Desc(guideline.FieldIssuedOn, guideline.FieldID)).All(ctx)
			if err != nil {
				return nil, err
			}
			all, err := f.describe(ctx, rows, today)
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
	f.registerReview(grp)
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
	today := Today()
	g, err := withLibraryEdges(f.DB.Guideline.Query().Where(guideline.IDEQ(id)), today).Only(ctx)
	if err != nil {
		return nil, err
	}
	described, err := f.describe(ctx, []*ent.Guideline{g}, today)
	if err != nil {
		return nil, err
	}
	revisions, err := g.QueryRevisions().
		Where(guidelinerevision.StatusNEQ(guidelinerevision.StatusDiscarded)).
		WithCreator().WithSubmitter().WithReviewRequester().WithApprover().
		Order(ent.Desc(guidelinerevision.FieldNumber)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	progress := toDTOs(revisions, func(r *ent.GuidelineRevision) RevisionProgress {
		return RevisionProgress{RevisionDTO: toRevisionDTO(r)}
	})
	if len(revisions) > 0 {
		revIDs := toDTOs(revisions, func(r *ent.GuidelineRevision) int64 { return r.ID })
		counts, err := f.chunkCounts(ctx, revIDs)
		if err != nil {
			return nil, err
		}
		for i, revision := range revisions {
			c := counts[revision.ID]
			progress[i].Chunks, progress[i].EmbeddedChunks = c.total, c.embedded
		}
	}
	return &body[detailsBody]{detailsBody{described[0], progress}}, nil
}

type chunkCount struct {
	total    int
	embedded int
}

func (f *Feature) chunkCounts(ctx context.Context, revisionIDs []int64) (map[int64]chunkCount, error) {
	type row struct {
		RevisionID int64 `json:"revision_id"`
		Count      int   `json:"count"`
	}
	var totals []row
	if err := f.DB.GuidelineChunk.Query().
		Where(guidelinechunk.RevisionIDIn(revisionIDs...)).
		GroupBy(guidelinechunk.FieldRevisionID).
		Aggregate(ent.Count()).
		Scan(ctx, &totals); err != nil {
		return nil, err
	}
	var embedded []row
	if err := f.DB.GuidelineChunk.Query().
		Where(guidelinechunk.RevisionIDIn(revisionIDs...), guidelinechunk.EmbeddingModelNotNil()).
		GroupBy(guidelinechunk.FieldRevisionID).
		Aggregate(ent.Count()).
		Scan(ctx, &embedded); err != nil {
		return nil, err
	}
	out := make(map[int64]chunkCount, len(revisionIDs))
	for _, r := range totals {
		c := out[r.RevisionID]
		c.total = r.Count
		out[r.RevisionID] = c
	}
	for _, r := range embedded {
		c := out[r.RevisionID]
		c.embedded = r.Count
		out[r.RevisionID] = c
	}
	return out, nil
}

// invalid reports a mistake on one field of the request.
func invalid(field, message string) error {
	return huma.Error422UnprocessableEntity(message, &huma.ErrorDetail{Location: "body." + field, Message: message})
}

// httpError maps whatever a step returned onto an HTTP error, and logs what the person can do nothing about.
func httpError(ctx context.Context, err error) huma.StatusError {
	if status, ok := errors.AsType[huma.StatusError](err); ok {
		return status
	}
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("You do not have permission to do this with guidelines.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound("Guideline not found.")
	default:
		slog.ErrorContext(ctx, "guideline request failed", "err", err)
		return huma.Error500InternalServerError("Something went wrong. Please try again.")
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := httpError(r.Context(), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status.GetStatus())
	_ = json.NewEncoder(w).Encode(status)
}
