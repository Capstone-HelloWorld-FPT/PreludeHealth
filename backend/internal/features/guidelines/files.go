package guidelines

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/rbac"
)

const (
	maxPDFBytes  = 64 << 20
	maxPages     = 5000
	formInMemory = 1 << 20 // The rest of the PDF waits in a temporary file.
)

type FileDTO struct {
	ID           int64  `json:"id"`
	SHA256       string `json:"sha256"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
	PageCount    int    `json:"page_count"`
}

func toFileDTO(f *ent.GuidelineFile) FileDTO {
	return FileDTO{ID: f.ID, SHA256: f.Sha256, OriginalName: f.OriginalName, SizeBytes: f.SizeBytes, PageCount: f.PageCount}
}

// fileKey is where a PDF lives in the private bucket. Named by its content, so storing it twice is harmless.
func fileKey(sha256 string) string { return "guidelines/" + sha256 + ".pdf" }

// upload stores the PDF and starts the guideline's draft. The Studio chooses import_key and sends it again on a retry,
// which then finds the draft it already started.
func (f *Feature) upload(w http.ResponseWriter, r *http.Request) {
	actor, err := f.require(r.Context(), rbac.GuidelinesImport)
	if err != nil {
		writeError(w, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, r, huma.Error404NotFound("Không tìm thấy hướng dẫn chuyên môn."))
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPDFBytes+formInMemory)
	if err := r.ParseMultipartForm(formInMemory); err != nil {
		if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
			err = huma.NewError(http.StatusRequestEntityTooLarge, "Tệp PDF lớn hơn 64 MB.")
		} else {
			err = huma.Error400BadRequest("Không đọc được tệp tải lên.")
		}
		writeError(w, r, err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()

	draft, err := parseDraft(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, invalid("file", "Hãy chọn một tệp PDF."))
		return
	}
	defer file.Close()
	hash := sha256.New()
	start := make([]byte, len("%PDF-"))
	if _, err := io.ReadFull(file, start); err != nil || string(start) != "%PDF-" {
		writeError(w, r, invalid("file", "Tệp này không phải PDF."))
		return
	}
	hash.Write(start)
	if _, err := io.Copy(hash, file); err != nil {
		writeError(w, r, err)
		return
	}
	draft.sha256, draft.sizeBytes = hex.EncodeToString(hash.Sum(nil)), header.Size
	name := []rune(path.Base(strings.ReplaceAll(header.Filename, `\`, "/")))
	draft.fileName = string(name[:min(len(name), 255)])

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		writeError(w, r, err)
		return
	}
	if err := f.Files.Put(r.Context(), fileKey(draft.sha256), "application/pdf", file, header.Size); err != nil {
		writeError(w, r, err)
		return
	}
	revision, err := f.startDraft(r.Context(), actor, id, *draft)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"revision": toRevisionDTO(revision)})
}

func parseDraft(r *http.Request) (*newDraft, error) {
	importKey, err := uuid.Parse(r.FormValue("import_key"))
	if err != nil {
		return nil, invalid("import_key", "Phải là một mã UUID.")
	}
	pages, err := strconv.Atoi(r.FormValue("page_count"))
	if err != nil || pages < 1 || pages > maxPages {
		return nil, invalid("page_count", "Phải nằm trong khoảng từ 1 đến 5000.")
	}
	draft := &newDraft{importKey: importKey, engine: strings.TrimSpace(r.FormValue("engine")), pageCount: pages}
	if draft.engine == "" || len(draft.engine) > 50 {
		return nil, invalid("engine", "Phải có từ 1 đến 50 ký tự.")
	}
	if version := strings.TrimSpace(r.FormValue("engine_version")); len(version) > 50 {
		return nil, invalid("engine_version", "Không được quá 50 ký tự.")
	} else if version != "" {
		draft.engineVersion = &version
	}
	return draft, nil
}

// download shows a guideline's PDF. The decrees are public, so whoever is shown a passage may open it.
func (f *Feature) download(w http.ResponseWriter, r *http.Request) {
	if _, err := f.require(r.Context(), rbac.GuidelinesView, rbac.GuidelinesAsk); err != nil {
		writeError(w, r, err)
		return
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeError(w, r, huma.Error404NotFound("Không tìm thấy tệp."))
		return
	}
	file, err := f.DB.GuidelineFile.Get(r.Context(), id)
	if err != nil {
		writeError(w, r, err)
		return
	}
	body, size, err := f.Files.Open(r.Context(), fileKey(file.Sha256))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer body.Close()
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, err := io.Copy(w, body); err != nil {
		slog.WarnContext(r.Context(), "guideline file was not sent whole", "file_id", id, "err", err)
	}
}
