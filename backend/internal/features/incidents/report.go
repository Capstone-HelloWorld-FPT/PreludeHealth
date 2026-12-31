package incidents

import (
	"context"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/incidentreport"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// preventionDays is how long the head has to record how to prevent an incident from happening again.
const preventionDays = 60

type ReportInput struct {
	Body struct {
		ClientKey         uuid.UUID `json:"client_key" doc:"Chosen by the client; sending the same key again reports nothing twice"`
		OccurredAt        time.Time `json:"occurred_at"`
		Place             string    `json:"place" minLength:"1" maxLength:"200" pattern:"\\S"`
		Description       string    `json:"description" minLength:"1" maxLength:"5000" pattern:"\\S"`
		Assessment        string    `json:"assessment" enum:"mild,moderate,severe" doc:"How it looked at first"`
		Level             string    `json:"level" enum:"NC0,NC1,NC2,NC3"`
		AffectedPerson    string    `json:"affected_person,omitempty" maxLength:"200" doc:"Empty when nobody was affected"`
		AffectedCondition string    `json:"affected_condition" minLength:"1" maxLength:"2000" pattern:"\\S"`
		FirstAid          string    `json:"first_aid" minLength:"1" maxLength:"2000" pattern:"\\S"`
		IsPatientTold     bool      `json:"is_patient_told"`
		IsFamilyTold      bool      `json:"is_family_told"`
		Witnesses         string    `json:"witnesses,omitempty" maxLength:"1000"`
	}
}

func (f *Feature) report(ctx context.Context, acc *ent.Account, in *ReportInput) (*rest.Body[incidentBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.IncidentsReport, rbac.IncidentsHandle); err != nil {
		return nil, err
	}
	body := &in.Body
	if body.OccurredAt.After(f.Now()) {
		return nil, rest.Invalid("occurred_at", "Thời điểm xảy ra không được ở trong tương lai.")
	}
	id, err := f.Once(ctx, acc.ID, body.ClientKey, "incident.report", func(db *ent.Client) (uuid.UUID, error) {
		create := db.IncidentReport.Create().
			SetOccurredAt(body.OccurredAt).SetPlace(body.Place).SetDescription(body.Description).
			SetAssessment(incidentreport.Assessment(body.Assessment)).SetLevel(incidentreport.Level(body.Level)).
			SetAffectedCondition(body.AffectedCondition).SetFirstAid(body.FirstAid).
			SetIsPatientTold(body.IsPatientTold).SetIsFamilyTold(body.IsFamilyTold).SetReportedBy(acc.ID).
			SetPreventionDueOn(f.Today().AddDate(0, 0, preventionDays)).SetCreatedAt(f.Now())
		if body.AffectedPerson != "" {
			create.SetAffectedPerson(body.AffectedPerson)
		}
		if body.Witnesses != "" {
			create.SetWitnesses(body.Witnesses)
		}
		report, err := create.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		entry := audit.By(acc.ID, "incident.reported")
		entry.OccurredAt = f.Now()
		if err := entry.On("incident_report", report.ID).Record(ctx, db); err != nil {
			return uuid.Nil, err
		}
		// A suspected serious injury can't wait, whatever level was chosen.
		if report.Level != incidentreport.LevelNC2 && report.Level != incidentreport.LevelNC3 &&
			report.Assessment != incidentreport.AssessmentSevere {
			return report.ID, nil
		}
		return report.ID, f.TellHolders(ctx, db, care.Notice{
			Type: "incident.serious", Title: "Có sự cố chuyên môn nghiêm trọng", Body: "Mở ứng dụng để xem và xử lý ngay.",
		}, rbac.IncidentsHandle)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, acc, &rest.ID{ID: id})
}
