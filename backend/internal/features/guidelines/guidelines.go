// Package guidelines is the library of Bộ Y tế's guidelines: the decrees, their PDFs, and the drafts that Prelude Studio
// extracts from them and people review.
package guidelines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

type Feature struct {
	DB       *ent.Client
	Checker  *rbac.Checker
	Files    *storage.S3
	OnChange func(context.Context)
}

// Register adds the slice's endpoints. The PDF's upload and download are plain handlers, since they stream.
func (f *Feature) Register(grp *huma.Group, mux *http.ServeMux, authenticator *authn.Authenticator) {
	mux.HandleFunc("POST /api/guidelines/{id}/revisions", authenticator.Handler(f.upload))
	mux.HandleFunc("GET /api/guideline-files/{id}", authenticator.Handler(f.download))

	add(f, grp, "guidelines-list", http.MethodGet, "/guidelines", "List the guideline library", 200, rbac.GuidelinesView, f.list)
	add(f, grp, "guidelines-create", http.MethodPost, "/guidelines", "Add a guideline", 201, rbac.GuidelinesImport, f.create)
	add(f, grp, "guidelines-get", http.MethodGet, "/guidelines/{id}", "Show a guideline and its revisions", 200, rbac.GuidelinesView, f.show)
	add(f, grp, "guidelines-update", http.MethodPut, "/guidelines/{id}", "Correct a guideline's details", 200, rbac.GuidelinesEdit, f.update)
	add(f, grp, "guidelines-delete", http.MethodDelete, "/guidelines/{id}", "Delete a guideline added by mistake", 204, rbac.GuidelinesImport, byID(f.destroy))

	const revision = "/guideline-revisions/{id}"
	add(f, grp, "guideline-revisions-get", http.MethodGet, revision, "Open a revision with its blocks", 200, rbac.GuidelinesView, f.open)
	add(f, grp, "guideline-revisions-discard", http.MethodDelete, revision, "Discard a draft", 204, rbac.GuidelinesImport, byID(f.discard))
	add(f, grp, "guideline-revisions-clone", http.MethodPost, revision+"/clones", "Start a draft from an earlier revision", 201, rbac.GuidelinesEdit, f.clone)
	add(f, grp, "guideline-blank-pages-update", http.MethodPut, revision+"/blank-pages", "Mark pages left blank on purpose", 200, rbac.GuidelinesEdit, f.setBlankPages)

	add(f, grp, "guideline-blocks-sync", http.MethodGet, revision+"/blocks", "Fetch blocks changed since a time, and who is working where", 200, rbac.GuidelinesView, f.sync)
	add(f, grp, "guideline-blocks-create", http.MethodPost, revision+"/blocks", "Add whole pages of blocks to a draft", 204, rbac.GuidelinesImport, f.addPages,
		func(op *huma.Operation) {
			// A long page range is up to 10 MB of text, sent from a clinic's connection.
			op.MaxBodyBytes, op.BodyReadTimeout = 10<<20, 5*time.Minute
		})
	add(f, grp, "guideline-blocks-update", http.MethodPatch, "/guideline-blocks/{id}", "Correct or approve a block", 200, rbac.GuidelinesEdit, f.updateBlock)

	add(f, grp, "guideline-claims-list", http.MethodGet, revision+"/claims", "List who is working on which pages", 200, rbac.GuidelinesView, f.listClaims)
	add(f, grp, "guideline-claims-save", http.MethodPost, revision+"/claims", "Claim pages to work on", 200, rbac.GuidelinesEdit, f.saveClaim)
	add(f, grp, "guideline-claims-release", http.MethodDelete, revision+"/claims", "Release your claimed pages", 204, rbac.GuidelinesEdit, byID(f.releaseClaim))

	add(f, grp, "guideline-outlines-get", http.MethodGet, revision+"/outline", "Preview a revision's sections, chunks and quality checks", 200, rbac.GuidelinesView, f.showOutline)
	add(f, grp, "guideline-submit", http.MethodPost, revision+"/submission", "Submit a draft for review", 204, rbac.GuidelinesEdit, byID(f.submit))
	add(f, grp, "guideline-withdraw", http.MethodDelete, revision+"/submission", "Take a submitted draft back", 204, rbac.GuidelinesEdit, byID(f.withdraw))
	add(f, grp, "guideline-approve", http.MethodPost, revision+"/approval", "Approve a submitted draft", 204, rbac.GuidelinesReview, byID(f.approve))
	add(f, grp, "guideline-reopen", http.MethodDelete, revision+"/approval", "Return an approved revision to a draft", 204, rbac.GuidelinesReview, byID(f.reopen))
	add(f, grp, "guideline-publish", http.MethodPost, revision+"/publication", "Publish a revision, in the background", 202, rbac.GuidelinesPublish, byID(f.requestPublication))
	add(f, grp, "guideline-archive", http.MethodDelete, revision+"/publication", "Take a published revision out of search", 204, rbac.GuidelinesArchive, byID(f.archive))
	add(f, grp, "guideline-request-changes", http.MethodPost, revision+"/change-requests", "Return a submitted draft with a note", 204, rbac.GuidelinesReview, f.requestChanges)
}

// IDInput is exported because Huma skips unexported embedded structs.
type IDInput struct {
	ID int64 `path:"id"`
}

type body[T any] struct {
	Body T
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

// byID is the handler of a step that only needs to know which one, and answers nothing.
func byID(step func(ctx context.Context, actor, id int64) error) func(context.Context, int64, *IDInput) (*struct{}, error) {
	return func(ctx context.Context, actor int64, in *IDInput) (*struct{}, error) {
		return nil, step(ctx, actor, in.ID)
	}
}

func (f *Feature) require(ctx context.Context, anyOf ...rbac.Permission) (int64, error) {
	p, _ := authn.FromContext(ctx)
	return p.Account.ID, f.Checker.RequireAny(ctx, p.Account, anyOf...)
}

func toDTOs[T, D any](rows []T, convert func(T) D) []D {
	out := make([]D, len(rows))
	for i, row := range rows {
		out[i] = convert(row)
	}
	return out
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
		return huma.Error403Forbidden("Bạn không có quyền thực hiện thao tác này với hướng dẫn chuyên môn.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound("Không tìm thấy hướng dẫn chuyên môn.")
	default:
		slog.ErrorContext(ctx, "guideline request failed", "err", err)
		return huma.Error500InternalServerError("Đã xảy ra lỗi. Hãy thử lại.")
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := httpError(r.Context(), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status.GetStatus())
	_ = json.NewEncoder(w).Encode(status)
}
