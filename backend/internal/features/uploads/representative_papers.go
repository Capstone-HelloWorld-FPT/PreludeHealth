package uploads

import (
	"net/http"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (f *Feature) showRepresentativeFile(fileOf func(*ent.Representative) *uuid.UUID) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		p, _ := authn.FromContext(ctx)
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
			return
		}
		row, err := f.DB.Representative.Query().Where(representative.IDEQ(id)).WithPatient().Only(ctx)
		if err != nil {
			fail(w, r, err)
			return
		}
		person := row.Edges.Patient
		editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
		actor, err := f.Require(ctx, p.Account, person, "representative", id, editor)
		if err == nil {
			err = f.LogView(ctx, actor, &care.Case{Patient: person}, "representative", id)
		}
		if err != nil {
			fail(w, r, err)
			return
		}
		fileID := fileOf(row)
		if fileID == nil {
			authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
			return
		}
		f.sendFile(w, r, *fileID)
	}
}
