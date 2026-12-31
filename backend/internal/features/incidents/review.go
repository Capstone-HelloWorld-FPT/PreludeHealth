package incidents

import (
	"context"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/incidentreport"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type ReviewInput struct {
	rest.ID
	Body struct {
		Level         *string `json:"level,omitempty" enum:"NC0,NC1,NC2,NC3"`
		IncidentGroup *string `json:"incident_group,omitempty" minLength:"1" maxLength:"200" pattern:"\\S"`
		CauseGroup    *string `json:"cause_group,omitempty" minLength:"1" maxLength:"200" pattern:"\\S"`
		Prevention    *string `json:"prevention,omitempty" minLength:"1" maxLength:"5000" pattern:"\\S"`
	}
}

// review changes only what was sent. What the reporter wrote stays as it is.
func (f *Feature) review(ctx context.Context, acc *ent.Account, in *ReviewInput) (*rest.Body[incidentBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.IncidentsHandle); err != nil {
		return nil, err
	}
	body := &in.Body
	err := f.InTx(ctx, func(db *ent.Client) error {
		update := db.IncidentReport.UpdateOneID(in.ID.ID)
		var changed []string
		if body.Level != nil {
			update.SetLevel(incidentreport.Level(*body.Level))
			changed = append(changed, "level")
		}
		if body.IncidentGroup != nil {
			update.SetIncidentGroup(*body.IncidentGroup)
			changed = append(changed, "incident_group")
		}
		if body.CauseGroup != nil {
			update.SetCauseGroup(*body.CauseGroup)
			changed = append(changed, "cause_group")
		}
		if body.Prevention != nil {
			update.SetPrevention(*body.Prevention).SetPreventionRecordedBy(acc.ID).SetPreventionRecordedAt(f.Now())
			changed = append(changed, "prevention")
		}
		if len(changed) == 0 {
			return rest.Invalid("level", "Hãy nhập ít nhất một nội dung cần ghi nhận.")
		}
		if err := update.Exec(ctx); err != nil {
			return err
		}
		entry := audit.By(acc.ID, "incident.reviewed")
		entry.OccurredAt = f.Now()
		return entry.On("incident_report", in.ID.ID).Changed(changed...).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, acc, &in.ID)
}
