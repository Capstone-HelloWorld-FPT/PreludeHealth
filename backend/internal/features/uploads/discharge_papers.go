package uploads

import (
	"net/http"

	"github.com/google/uuid"

	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (f *Feature) showDischargePaper(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	examination, err := f.DB.ClinicalRecord.Get(ctx, id)
	if err != nil {
		fail(w, r, err)
		return
	}
	cs, err := f.Case(ctx, f.DB, examination.EpisodeID)
	if err != nil {
		fail(w, r, err)
		return
	}
	actor, err := f.Require(ctx, p.Account, cs.Patient, "clinical_record", id,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll})
	if err == nil {
		err = f.LogView(ctx, actor, cs, "clinical_record", id)
	}
	if err != nil {
		fail(w, r, err)
		return
	}
	if examination.DischargePaperFileID == nil {
		authn.WriteProblem(w, http.StatusNotFound, "Không tìm thấy.")
		return
	}
	f.sendFile(w, r, *examination.DischargePaperFileID)
}
