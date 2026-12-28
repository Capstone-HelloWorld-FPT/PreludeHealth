package guidelines

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/internal/features/guidelines/outline"
	"preludehealth/backend/internal/platform/rbac"
)

type outlineBody struct {
	outline.Outline
	PendingBlocks int   `json:"pending_blocks"`
	MissingPages  int   `json:"missing_pages"`
	PageCount     int   `json:"page_count"`
	BlankPages    []int `json:"blank_pages"`
}

func (f *Feature) registerReviewing(grp *huma.Group) {
	add(f, grp, "guideline-outlines-get", http.MethodGet, "/guideline-revisions/{id}/outline",
		"Preview a revision's sections, chunks and quality checks", 200, rbac.GuidelinesView,
		func(ctx context.Context, _ int64, in *IDInput) (*body[outlineBody], error) {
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
		})

	for _, step := range []struct {
		id, method, path, summary string
		status                    int
		permission                rbac.Permission
		run                       func(ctx context.Context, actor, revisionID int64) error
	}{
		{"guideline-submit", http.MethodPost, "submission", "Submit a draft for review", 204, rbac.GuidelinesEdit, f.submit},
		{"guideline-withdraw", http.MethodDelete, "submission", "Take a submitted draft back", 204, rbac.GuidelinesEdit, f.withdraw},
		{"guideline-approve", http.MethodPost, "approval", "Approve a submitted draft", 204, rbac.GuidelinesReview, f.approve},
		{"guideline-reopen", http.MethodDelete, "approval", "Return an approved revision to a draft", 204, rbac.GuidelinesReview, f.reopen},
		{"guideline-publish", http.MethodPost, "publication", "Publish a revision, in the background", 202, rbac.GuidelinesPublish, f.requestPublication},
		{"guideline-archive", http.MethodDelete, "publication", "Take a published revision out of search", 204, rbac.GuidelinesArchive, f.archive},
	} {
		add(f, grp, step.id, step.method, "/guideline-revisions/{id}/"+step.path, step.summary, step.status, step.permission,
			func(ctx context.Context, actor int64, in *IDInput) (*struct{}, error) {
				return nil, step.run(ctx, actor, in.ID)
			})
	}
	add(f, grp, "guideline-request-changes", http.MethodPost, "/guideline-revisions/{id}/change-requests",
		"Return a submitted draft with a note", 204, rbac.GuidelinesReview,
		func(ctx context.Context, actor int64, in *struct {
			IDInput
			Body struct {
				Note string `json:"note" minLength:"5" maxLength:"2000"`
			}
		}) (*struct{}, error) {
			return nil, f.requestChanges(ctx, actor, in.ID, in.Body.Note)
		})
}
