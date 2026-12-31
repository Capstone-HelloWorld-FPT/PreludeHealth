// Package exercisevideos takes the videos of exercises done at home, and shows them to the few who may see them.
package exercisevideos

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/exercisevideo"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/storage"
)

const (
	maxBytes   = 100 << 20
	maxSeconds = 2 * 60
)

type Feature struct {
	*care.Clinic
	Bucket *storage.S3
}

func (f *Feature) Register(mux *http.ServeMux, authenticator *authn.Authenticator) {
	mux.HandleFunc("PUT /api/exercise-results/{id}/video", authenticator.Handler(f.store))
	mux.HandleFunc("GET /api/exercise-videos/{id}", authenticator.Handler(f.show))
}

func keyOf(id uuid.UUID) string { return "exercise-videos/" + id.String() }

// open finds the answer's patient and checks who asks. Those who record the exercise may upload; the main doctor and the
// therapists may also watch.
func (f *Feature) open(r *http.Request, resultID uuid.UUID, isUpload bool) (care.Actor, *care.Case, error) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	result, err := f.DB.ExerciseResult.Get(ctx, resultID)
	if err != nil {
		return care.Actor{}, nil, err
	}
	cs, err := f.Case(ctx, f.DB, result.EpisodeID)
	if err != nil {
		return care.Actor{}, nil, err
	}
	allowed := []care.Party{
		{Relation: care.Decider}, {Relation: care.Patient}, {Relation: care.Caregiver, Group: care.RoadmapGroup},
	}
	if !isUpload {
		allowed = append(allowed,
			care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
			care.Party{Relation: care.Therapist, Permission: rbac.TherapySessionsRecord})
	}
	actor, err := f.Require(ctx, p.Account, cs.Patient, "exercise_result", resultID, allowed...)
	if err == nil && isUpload && result.TherapySessionID != nil {
		err = rbac.ErrForbidden
	}
	return actor, cs, err
}

// store takes the file itself as the body, for an exercise the patient marked at home.
func (f *Feature) store(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	resultID, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	actor, cs, err := f.open(r, resultID, true)
	if err != nil {
		fail(w, r, err)
		return
	}
	agreed, err := f.Consents.Agrees(ctx, f.DB, cs.Patient.ID, care.VideoPurpose)
	if err != nil {
		fail(w, r, err)
		return
	}
	if !agreed {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Người bệnh chưa đồng ý quay video.")
		return
	}

	// The upload of a large video outlasts the server's usual limits.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(10 * time.Minute))
	file, err := os.CreateTemp("", "exercise-video-*")
	if err != nil {
		fail(w, r, err)
		return
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	size, err := io.Copy(file, http.MaxBytesReader(w, r.Body, maxBytes))
	if _, isTooLarge := errors.AsType[*http.MaxBytesError](err); isTooLarge {
		authn.WriteProblem(w, http.StatusRequestEntityTooLarge, "Video lớn hơn 100 MB.")
		return
	}
	if err != nil {
		authn.WriteProblem(w, http.StatusBadRequest, "Không đọc được tệp tải lên.")
		return
	}
	contentType, seconds, ok := probe(file, size)
	if !ok {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Hãy gửi video MP4 hoặc MOV.")
		return
	}
	if seconds > maxSeconds {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Video dài hơn 2 phút.")
		return
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		fail(w, r, err)
		return
	}
	id := uuid.Must(uuid.NewV7())
	if err := f.Bucket.Put(ctx, keyOf(id), contentType, file, size); err != nil {
		fail(w, r, err)
		return
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		err := db.ExerciseVideo.Create().SetID(id).SetExerciseResultID(resultID).SetEpisodeID(cs.Episode.ID).
			SetContentType(contentType).SetSizeBytes(size).SetSeconds(seconds).SetUploadedBy(p.Account.ID).
			SetCreatedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		return f.Log(ctx, db, actor, cs, "exercise.video_sent", "exercise_video", id)
	})
	if err != nil {
		if deleteErr := f.Bucket.Delete(ctx, keyOf(id)); deleteErr != nil {
			slog.WarnContext(ctx, "unused video was not deleted", "video_id", id, "err", deleteErr)
		}
		if ent.IsConstraintError(err) {
			authn.WriteProblem(w, http.StatusConflict, "Lần tập này đã có video.")
			return
		}
		fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"video_id": id, "seconds": seconds})
}

func (f *Feature) show(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	video, err := f.DB.ExerciseVideo.Query().Where(exercisevideo.IDEQ(id)).Only(ctx)
	if err != nil {
		fail(w, r, err)
		return
	}
	actor, cs, err := f.open(r, video.ExerciseResultID, false)
	if err != nil {
		fail(w, r, err)
		return
	}
	// Every view is logged, the patient's own too, and nothing is sent when it can't be.
	entry := audit.By(p.Account.ID, "exercise.video_viewed")
	entry.PatientID, entry.OccurredAt = &cs.Patient.ID, f.Now()
	role := string(actor.Party.Relation)
	entry.ActorRole = &role
	if err := entry.On("exercise_video", id).Record(ctx, f.DB); err != nil {
		fail(w, r, err)
		return
	}
	content, size, err := f.Bucket.Open(ctx, keyOf(id))
	if err != nil {
		fail(w, r, err)
		return
	}
	defer content.Close()
	w.Header().Set("Content-Type", video.ContentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if size >= 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	if _, err := io.Copy(w, content); err != nil {
		slog.WarnContext(ctx, "video was not sent whole", "video_id", id, "err", err)
	}
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		authn.WriteProblem(w, http.StatusForbidden, "Bạn không có quyền thực hiện thao tác này.")
	case ent.IsNotFound(err):
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
	default:
		slog.ErrorContext(r.Context(), "exercise video request failed", "err", err)
		authn.WriteProblem(w, http.StatusInternalServerError, "Đã xảy ra lỗi.")
	}
}
