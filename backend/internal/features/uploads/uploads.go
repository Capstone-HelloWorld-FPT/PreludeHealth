// Package uploads keeps the files people attach as evidence, such as a signed consent, in the private bucket.
package uploads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicalrecord"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/ent/upload"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

const maxBytes = 10 << 20

type Feature struct {
	*care.Clinic
	Bucket *storage.S3
}

func (f *Feature) Register(mux *http.ServeMux, authenticator *authn.Authenticator) {
	mux.HandleFunc("POST /api/treatment-consent-files", authenticator.Handler(
		f.store(upload.KindTreatmentConsent, rbac.TreatmentConsentsRecord, rbac.RoadmapsApprove)))
	mux.HandleFunc("GET /api/treatment-consents/{id}/file", authenticator.Handler(f.showConsent))
	mux.HandleFunc("POST /api/head-delegation-files", authenticator.Handler(
		f.store(upload.KindDelegationDocument, rbac.HeadDelegationsManage)))
	mux.HandleFunc("GET /api/head-delegations/{id}/{file}", authenticator.Handler(f.showDelegationFile))
	storeDischargePaper := f.store(upload.KindDischargePaper, rbac.VisitsManage)
	mux.HandleFunc("POST /api/discharge-paper-files", authenticator.Handler(storeDischargePaper))
	mux.HandleFunc("GET /api/examinations/{id}/discharge-paper", authenticator.Handler(f.showDischargePaper))
	storeRepresentativePaper := f.store(upload.KindRepresentativePaper, rbac.PatientsUpdate)
	mux.HandleFunc("POST /api/representative-paper-files", authenticator.Handler(storeRepresentativePaper))
	storeIdentityPaper := f.store(upload.KindIdentityPaper, rbac.PatientsUpdate)
	mux.HandleFunc("POST /api/identity-paper-files", authenticator.Handler(storeIdentityPaper))
	storeAdvanceWish := f.store(upload.KindAdvanceWish, rbac.TreatmentConsentsDecide)
	mux.HandleFunc("POST /api/advance-wish-files", authenticator.Handler(storeAdvanceWish))
	showPaper := f.showRepresentativeFile(func(r *ent.Representative) *uuid.UUID { return r.PaperFileID })
	mux.HandleFunc("GET /api/representatives/{id}/paper", authenticator.Handler(showPaper))
	showIdentity := f.showRepresentativeFile(func(r *ent.Representative) *uuid.UUID { return r.IdentityFileID })
	mux.HandleFunc("GET /api/representatives/{id}/identity", authenticator.Handler(showIdentity))
}

// Files is care.Files on the uploads table.
type Files struct{}

var _ care.Files = Files{}

func (Files) IsUsable(ctx context.Context, db *ent.Client, id uuid.UUID, kind string, accountID int64) (bool, error) {
	// Two entries with the same file wait for each other here.
	file, err := db.Upload.Query().
		Where(upload.IDEQ(id), upload.KindEQ(upload.Kind(kind)), upload.UploadedByEQ(accountID)).ForUpdate().Only(ctx)
	if ent.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	isUsed := false
	switch file.Kind {
	case upload.KindDischargePaper:
		isUsed, err = db.ClinicalRecord.Query().Where(clinicalrecord.DischargePaperFileIDEQ(id)).Exist(ctx)
	case upload.KindRepresentativePaper, upload.KindIdentityPaper:
		isUsed, err = db.Representative.Query().
			Where(representative.Or(representative.PaperFileIDEQ(id), representative.IdentityFileIDEQ(id))).Exist(ctx)
	default:
		// One signature proves one decision.
		isUsed, err = db.TreatmentConsent.Query().Where(treatmentconsent.EvidenceFileIDEQ(id)).Exist(ctx)
	}
	return !isUsed, err
}

func keyOf(id uuid.UUID) string { return "uploads/" + id.String() }

// store takes the file itself as the body, and reads its type from the content.
func (f *Feature) store(kind upload.Kind, anyOf ...rbac.Permission) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { f.storeAs(w, r, kind, anyOf...) }
}

func (f *Feature) storeAs(w http.ResponseWriter, r *http.Request, kind upload.Kind, anyOf ...rbac.Permission) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	if err := f.RequirePermission(ctx, p.Account, anyOf...); err != nil {
		fail(w, r, err)
		return
	}
	content, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
	if _, isTooLarge := errors.AsType[*http.MaxBytesError](err); isTooLarge {
		authn.WriteProblem(w, http.StatusRequestEntityTooLarge, "Tệp lớn hơn 10 MB.")
		return
	}
	if err != nil {
		authn.WriteProblem(w, http.StatusBadRequest, "Không đọc được tệp tải lên.")
		return
	}
	contentType := http.DetectContentType(content)
	if contentType != "application/pdf" && contentType != "image/jpeg" && contentType != "image/png" {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Hãy đính kèm tệp PDF, JPEG hoặc PNG.")
		return
	}
	id := uuid.Must(uuid.NewV7())
	if err := f.Bucket.Put(ctx, keyOf(id), contentType, bytes.NewReader(content), int64(len(content))); err != nil {
		fail(w, r, err)
		return
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		err := db.Upload.Create().SetID(id).SetKind(kind).SetContentType(contentType).
			SetSizeBytes(int64(len(content))).SetUploadedBy(p.Account.ID).SetCreatedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		return audit.By(p.Account.ID, "upload.stored").On("upload", id).Record(ctx, db)
	})
	if err != nil {
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]uuid.UUID{"file_id": id})
}

// showConsent sends the signature behind a consent to those who may see the roadmap.
func (f *Feature) showConsent(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	consent, err := f.DB.TreatmentConsent.Get(ctx, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	cs, err := f.Case(ctx, f.DB, consent.EpisodeID)
	if err != nil {
		fail(w, r, err)
		return
	}
	actor, err := f.Require(ctx, p.Account, cs.Patient, "treatment_consent", id,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll})
	if err == nil {
		err = f.LogView(ctx, actor, cs, "treatment_consent", id)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if consent.EvidenceFileID == nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	f.sendFile(w, r, *consent.EvidenceFileID)
}

// showDelegationFile sends the signed document or the authority's approval behind a head delegation.
func (f *Feature) showDelegationFile(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	if err := f.RequirePermission(ctx, p.Account, rbac.HeadDelegationsManage); err != nil {
		fail(w, r, err)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	delegation, err := f.DB.HeadDelegation.Get(ctx, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	switch file := r.PathValue("file"); {
	case file == "document":
		f.sendFile(w, r, delegation.DocumentFileID)
	case file == "approval" && delegation.ApprovalFileID != nil:
		f.sendFile(w, r, *delegation.ApprovalFileID)
	default:
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
	}
}

func (f *Feature) sendFile(w http.ResponseWriter, r *http.Request, id uuid.UUID) {
	ctx := r.Context()
	file, err := f.DB.Upload.Get(ctx, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	content, size, err := f.Bucket.Open(ctx, keyOf(file.ID))
	if err != nil {
		fail(w, r, err)
		return
	}
	defer content.Close()
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, err := io.Copy(w, content); err != nil {
		slog.WarnContext(ctx, "file was not sent whole", "upload_id", id, "err", err)
	}
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		authn.WriteProblem(w, http.StatusForbidden, "Bạn không có quyền thực hiện thao tác này.")
	case ent.IsNotFound(err):
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
	default:
		slog.ErrorContext(r.Context(), "upload request failed", "err", err)
		authn.WriteProblem(w, http.StatusInternalServerError, "Đã xảy ra lỗi.")
	}
}
