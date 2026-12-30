package care

import (
	"context"
	"slices"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/roadmapversion"
	"preludehealth/backend/ent/treatmentconsent"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/rbac"
)

// LatestConsent is the latest decision about this version, or an earlier one it adds nothing to. Nil without any.
func LatestConsent(ctx context.Context, db *ent.Client, version *ent.RoadmapVersion) (*ent.TreatmentConsent, error) {
	root := version.ID
	if version.ConsentRootID != nil {
		root = *version.ConsentRootID
	}
	consent, err := db.TreatmentConsent.Query().
		Where(treatmentconsent.HasRoadmapVersionWith(roadmapversion.Or(roadmapversion.IDEQ(root), roadmapversion.ConsentRootIDEQ(root)))).
		Order(ent.Desc(treatmentconsent.FieldDecidedAt, treatmentconsent.FieldID)).WithExplainer().First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return consent, err
}

func IsOpenForClinic(latest *ent.TreatmentConsent, version *ent.RoadmapVersion) bool {
	if latest == nil {
		return true
	}
	isClinicAnswer := latest.DeciderKind == treatmentconsent.DeciderKindClinic && latest.RoadmapVersionID == version.ID
	return latest.Decision != treatmentconsent.DecisionAgreed && !isClinicAnswer
}

func (c *Clinic) AskClinicToDecide(ctx context.Context, db *ent.Client, version *ent.RoadmapVersion, person *ent.Patient) error {
	latest, err := LatestConsent(ctx, db, version)
	if err != nil || version.ClinicAskedAt != nil || !IsOpenForClinic(latest, version) {
		return err
	}
	deciders, err := c.HolderIDs(ctx, db, rbac.TreatmentConsentsDecide)
	if err != nil {
		return err
	}
	patientAccount := Or0(person.AccountID)
	everyoneElse := slices.DeleteFunc(deciders, func(id int64) bool { return id == patientAccount })
	if err := version.Update().SetClinicAskedAt(c.Now()).Exec(ctx); err != nil {
		return err
	}
	return c.Tell(ctx, db, Notice{
		Type: "treatment_consent.clinic_decision_needed", Title: "Cần quyết việc điều trị",
		Body: "Một lộ trình đang chờ bạn quyết định thay người bệnh. Mở ứng dụng để xem.",
	}, everyoneElse...)
}

func (c *Clinic) AskClinicAboutRunning(ctx context.Context, db *ent.Client, person *ent.Patient) error {
	versions, err := db.RoadmapVersion.Query().Where(
		roadmapversion.StatusEQ(roadmapversion.StatusApproved),
		roadmapversion.HasEpisodeWith(
			treatmentepisode.PatientIDEQ(person.ID), treatmentepisode.StatusEQ(treatmentepisode.StatusAdmitted),
		),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, version := range versions {
		if err := c.AskClinicToDecide(ctx, db, version, person); err != nil {
			return err
		}
	}
	return nil
}
