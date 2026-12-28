package documents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/document"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/rbac"
)

const (
	maxPDFBytes  = 64 << 20
	maxPages     = 5000
	formInMemory = 1 << 20 // The rest of the PDF waits in a temporary file.
)

// fileKey is where a PDF lives in the private bucket. Named by its content, so storing it twice is harmless.
func fileKey(sha256 string) string { return "documents/" + sha256 + ".pdf" }

// upload stores a PDF with its metadata. Uploading the same PDF again answers with the document it already made.
func (f *Feature) upload(w http.ResponseWriter, r *http.Request) {
	actor, err := f.require(r.Context(), rbac.GuidelinesImport)
	if err != nil {
		writeError(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPDFBytes+formInMemory)
	if err := r.ParseMultipartForm(formInMemory); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			err = huma.NewError(http.StatusRequestEntityTooLarge, "The PDF is larger than 64 MB.")
		} else {
			err = huma.Error400BadRequest("The upload could not be read.")
		}
		writeError(w, r, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, invalidFile("Choose a PDF."))
		return
	}
	defer file.Close()

	d, err := f.store(r.Context(), actor, file, header)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(d.Body)
}

func (f *Feature) store(ctx context.Context, actor int64, file multipart.File, header *multipart.FileHeader) (*body[documentBody], error) {
	info, err := readInfo(ctx, file, header.Size)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		slog.WarnContext(ctx, "uploaded PDF could not be opened", "err", err)
		return nil, invalidFile("This file is not a PDF, is damaged, or needs a password.")
	}
	if info.pages < 1 || info.pages > maxPages {
		return nil, invalidFile("The PDF must have between 1 and 5000 pages.")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return nil, err
	}
	sum := hex.EncodeToString(hash.Sum(nil))
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if err := f.Files.Put(ctx, fileKey(sum), "application/pdf", file, header.Size); err != nil {
		return nil, err
	}

	name := []rune(clean(path.Base(strings.ReplaceAll(header.Filename, `\`, "/"))))
	id, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (int64, error) {
		id, err := tx.Document.Create().
			SetSha256(sum).SetOriginalName(string(name[:min(len(name), 255)])).SetSizeBytes(header.Size).
			SetPageCount(info.pages).SetPdfTitle(info.title).SetPdfAuthor(info.author).SetPdfCreator(info.creator).
			SetNillablePdfCreatedAt(info.createdAt).SetUploadedBy(actor).
			OnConflictColumns(document.FieldSha256).Ignore().ID(ctx)
		if err != nil {
			return 0, err
		}
		return id, audit.By(actor, "document.uploaded").On("document", id).Record(ctx, tx.Client())
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, actor, &IDInput{ID: id})
}

func (f *Feature) download(w http.ResponseWriter, r *http.Request) {
	if _, err := f.require(r.Context(), rbac.GuidelinesView); err != nil {
		writeError(w, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, r, huma.Error404NotFound("Document not found."))
		return
	}
	d, err := f.DB.Document.Get(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	content, size, err := f.Files.Open(r.Context(), fileKey(d.Sha256))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer content.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, err := io.Copy(w, content); err != nil {
		slog.WarnContext(r.Context(), "document was not sent whole", "document_id", id, "err", err)
	}
}

func invalidFile(message string) error {
	return huma.Error422UnprocessableEntity(message, &huma.ErrorDetail{Location: "body.file", Message: message})
}
