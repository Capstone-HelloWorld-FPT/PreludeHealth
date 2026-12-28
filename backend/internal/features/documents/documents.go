// Package documents reads guideline PDFs into Markdown on the web: upload a PDF, look at what it is, have it read in the
// background, then compare the text with the PDF.
package documents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/document"
	"preludehealth/backend/ent/documentpage"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

type Feature struct {
	DB      *ent.Client
	Checker *rbac.Checker
	Files   *storage.S3
	// CanProcess is false when no model is configured to read the pages.
	CanProcess bool
}

// Register adds the slice's endpoints. The PDF's upload and download are plain handlers, since they stream.
func (f *Feature) Register(grp *huma.Group, mux *http.ServeMux, authenticator *authn.Authenticator) {
	mux.HandleFunc("POST /api/documents", authenticator.Handler(f.upload))
	mux.HandleFunc("GET /api/documents/{id}/file", authenticator.Handler(f.download))

	add(f, grp, "documents-list", http.MethodGet, "/documents", "List the uploaded PDFs", 200, rbac.GuidelinesView, f.list)
	add(f, grp, "documents-get", http.MethodGet, "/documents/{id}", "Show a PDF's metadata and progress", 200, rbac.GuidelinesView, f.show)
	add(f, grp, "documents-pages", http.MethodGet, "/documents/{id}/pages", "Read the pages as Markdown", 200, rbac.GuidelinesView, f.pages)
	add(f, grp, "documents-process", http.MethodPost, "/documents/{id}/processing", "Read a range of pages, in the background", 202, rbac.GuidelinesImport, f.process)
}

// IDInput is exported because Huma skips unexported embedded structs.
type IDInput struct {
	ID int64 `path:"id"`
}

type body[T any] struct {
	Body T
}

// PageRange is a run of consecutive pages, both ends included.
type PageRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type DocumentDTO struct {
	ID           int64       `json:"id"`
	OriginalName string      `json:"original_name"`
	SizeBytes    int64       `json:"size_bytes"`
	PageCount    int         `json:"page_count"`
	PagesDone    int         `json:"pages_done" doc:"How many pages have been read"`
	PagesRead    []PageRange `json:"pages_read" doc:"Which pages have been read, in order"`
	FromPage     *int        `json:"from_page" doc:"The first page last asked for"`
	ToPage       *int        `json:"to_page"`
	PDFTitle     string      `json:"pdf_title"`
	PDFAuthor    string      `json:"pdf_author"`
	PDFCreator   string      `json:"pdf_creator" doc:"The program that made the PDF"`
	PDFCreatedAt *time.Time  `json:"pdf_created_at"`
	Status       string      `json:"status" enum:"uploaded,processing,ready,failed"`
	Error        *string     `json:"error"`
	CreatedAt    time.Time   `json:"created_at"`
}

func toDTO(d *ent.Document, read []PageRange) DocumentDTO {
	if read == nil {
		read = []PageRange{}
	}
	pagesDone := 0
	for _, r := range read {
		pagesDone += r.To - r.From + 1
	}
	return DocumentDTO{
		ID: d.ID, OriginalName: d.OriginalName, SizeBytes: d.SizeBytes, PageCount: d.PageCount, PagesDone: pagesDone, PagesRead: read,
		FromPage: d.FromPage, ToPage: d.ToPage,
		PDFTitle: d.PdfTitle, PDFAuthor: d.PdfAuthor, PDFCreator: d.PdfCreator, PDFCreatedAt: d.PdfCreatedAt,
		Status: string(d.Status), Error: d.Error, CreatedAt: d.CreatedAt,
	}
}

type listBody struct {
	Documents []DocumentDTO `json:"documents" doc:"Newest first"`
}

func (f *Feature) list(ctx context.Context, _ int64, _ *struct{}) (*body[listBody], error) {
	rows, err := f.DB.Document.Query().Order(ent.Desc(document.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	read, err := pagesRead(ctx, f.DB.DocumentPage.Query())
	if err != nil {
		return nil, err
	}
	out := make([]DocumentDTO, len(rows))
	for i, d := range rows {
		out[i] = toDTO(d, read[d.ID])
	}
	return &body[listBody]{listBody{out}}, nil
}

type documentBody struct {
	Document DocumentDTO `json:"document"`
}

func (f *Feature) show(ctx context.Context, _ int64, in *IDInput) (*body[documentBody], error) {
	d, err := f.DB.Document.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	read, err := pagesRead(ctx, d.QueryPages())
	return &body[documentBody]{documentBody{toDTO(d, read[d.ID])}}, err
}

// pagesRead groups the pages into ranges, by document.
func pagesRead(ctx context.Context, query *ent.DocumentPageQuery) (map[int64][]PageRange, error) {
	var rows []struct {
		DocumentID int64 `json:"document_id"`
		Page       int   `json:"page"`
	}
	if err := query.Order(ent.Asc(documentpage.FieldDocumentID, documentpage.FieldPage)).
		Select(documentpage.FieldDocumentID, documentpage.FieldPage).Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := make(map[int64][]PageRange)
	for _, row := range rows {
		ranges := out[row.DocumentID]
		if last := len(ranges) - 1; last >= 0 && ranges[last].To == row.Page-1 {
			ranges[last].To = row.Page
		} else {
			out[row.DocumentID] = append(ranges, PageRange{row.Page, row.Page})
		}
	}
	return out, nil
}

type PageDTO struct {
	Page     int    `json:"page"`
	Markdown string `json:"markdown"`
}

type pagesBody struct {
	Pages []PageDTO `json:"pages" doc:"The pages read so far, in order"`
}

func (f *Feature) pages(ctx context.Context, _ int64, in *IDInput) (*body[pagesBody], error) {
	d, err := f.DB.Document.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	rows, err := d.QueryPages().Order(ent.Asc(documentpage.FieldPage)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PageDTO, len(rows))
	for i, p := range rows {
		out[i] = PageDTO{Page: p.Page, Markdown: p.Markdown}
	}
	return &body[pagesBody]{pagesBody{out}}, nil
}

type processInput struct {
	IDInput
	Body struct {
		From int `json:"from" minimum:"1" doc:"The first page to read"`
		To   int `json:"to" minimum:"1" doc:"The last page to read"`
	}
}

// process asks the Processor to read a range of pages. Those that were read before are skipped.
func (f *Feature) process(ctx context.Context, actor int64, in *processInput) (*struct{}, error) {
	if !f.CanProcess {
		return nil, huma.Error503ServiceUnavailable("No model is configured to read PDFs.")
	}
	return nil, db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		d, err := tx.Document.Get(ctx, in.ID)
		if err != nil {
			return err
		}
		from, to := in.Body.From, in.Body.To
		if from > to || to > d.PageCount {
			return huma.Error422UnprocessableEntity(fmt.Sprintf("Choose pages between 1 and %d, the first one first.", d.PageCount))
		}
		read, err := d.QueryPages().Where(documentpage.PageGTE(from), documentpage.PageLTE(to)).Count(ctx)
		if err != nil {
			return err
		}
		if read == to-from+1 {
			return huma.Error409Conflict("These pages have already been read.")
		}
		started, err := tx.Document.Update().
			Where(document.IDEQ(in.ID), document.StatusNEQ(document.StatusProcessing)).
			SetStatus(document.StatusProcessing).SetFromPage(from).SetToPage(to).ClearError().Save(ctx)
		if err != nil {
			return err
		}
		if started == 0 {
			return huma.Error409Conflict("This PDF is already being read.")
		}
		return audit.By(actor, "document.processing_requested").On("document", in.ID).Record(ctx, tx.Client())
	})
}

// add registers an operation that needs a permission. Its handler gets the ID of the account that asked.
func add[I, O any](f *Feature, grp *huma.Group, id, method, path, summary string, status int, permission rbac.Permission,
	handle func(ctx context.Context, actor int64, in *I) (*O, error),
) {
	op := huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Tags: []string{"Documents"}, DefaultStatus: status}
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

func (f *Feature) require(ctx context.Context, permission rbac.Permission) (int64, error) {
	p, _ := authn.FromContext(ctx)
	return p.Account.ID, f.Checker.RequireAny(ctx, p.Account, permission)
}

// httpError maps whatever a step returned onto an HTTP error, and logs what the person can do nothing about.
func httpError(ctx context.Context, err error) huma.StatusError {
	if status, ok := errors.AsType[huma.StatusError](err); ok {
		return status
	}
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("You do not have permission to do this with documents.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound("Document not found.")
	default:
		slog.ErrorContext(ctx, "document request failed", "err", err)
		return huma.Error500InternalServerError("Something went wrong. Please try again.")
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := httpError(r.Context(), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status.GetStatus())
	_ = json.NewEncoder(w).Encode(status)
}
