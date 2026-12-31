// Package incidents keeps reports of medical incidents, apart from patients' records. Only whoever wrote a report and
// the head of department may see it.
package incidents

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/incidentreport"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Incidents"
	rest.Add(grp, tag, "incidents-list", http.MethodGet, "/incidents", "List the incident reports I may see", 200, f.list)
	rest.Add(grp, tag, "incidents-report", http.MethodPost, "/incidents", "Report an incident", 201, f.report)
	rest.Add(grp, tag, "incidents-show", http.MethodGet, "/incidents/{id}", "Open an incident report", 200, f.show)
	rest.Add(grp, tag, "incidents-review", http.MethodPatch, "/incidents/{id}", "Rank an incident and record how to prevent it", 200, f.review)
}

type IncidentDTO struct {
	ID                   uuid.UUID       `json:"id"`
	OccurredAt           time.Time       `json:"occurred_at"`
	Place                string          `json:"place"`
	Description          string          `json:"description"`
	Assessment           string          `json:"assessment" enum:"mild,moderate,severe"`
	Level                string          `json:"level" enum:"NC0,NC1,NC2,NC3"`
	AffectedPerson       *string         `json:"affected_person"`
	AffectedCondition    string          `json:"affected_condition"`
	FirstAid             string          `json:"first_aid"`
	IsPatientTold        bool            `json:"is_patient_told"`
	IsFamilyTold         bool            `json:"is_family_told"`
	Witnesses            *string         `json:"witnesses"`
	ReportedBy           care.AccountRef `json:"reported_by"`
	ReportedAt           time.Time       `json:"reported_at"`
	IncidentGroup        *string         `json:"incident_group"`
	CauseGroup           *string         `json:"cause_group"`
	Prevention           *string         `json:"prevention"`
	PreventionDueOn      string          `json:"prevention_due_on" format:"date"`
	PreventionRecordedAt *time.Time      `json:"prevention_recorded_at"`
	MayReview            bool            `json:"may_review"`
}

type incidentsBody struct {
	Incidents []IncidentDTO `json:"incidents" doc:"Newest first"`
}

type incidentBody struct {
	Incident IncidentDTO `json:"incident"`
}

// isHead says whether the account handles every report, after refusing whoever may not even write one.
func (f *Feature) isHead(ctx context.Context, acc *ent.Account) (bool, error) {
	if err := f.RequirePermission(ctx, acc, rbac.IncidentsReport, rbac.IncidentsHandle); err != nil {
		return false, err
	}
	return f.Holds(ctx, acc, rbac.IncidentsHandle)
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[incidentsBody], error) {
	isHead, err := f.isHead(ctx, acc)
	if err != nil {
		return nil, err
	}
	query := f.DB.IncidentReport.Query()
	if !isHead {
		query.Where(incidentreport.ReportedByEQ(acc.ID))
	}
	rows, err := query.Order(ent.Desc(incidentreport.FieldOccurredAt, incidentreport.FieldID)).WithReporter().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]IncidentDTO, len(rows))
	for i, row := range rows {
		out[i] = toDTO(row, isHead)
	}
	return rest.OK(incidentsBody{out})
}

func (f *Feature) show(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[incidentBody], error) {
	isHead, err := f.isHead(ctx, acc)
	if err != nil {
		return nil, err
	}
	report, err := f.DB.IncidentReport.Query().Where(incidentreport.IDEQ(in.ID)).WithReporter().Only(ctx)
	if err != nil {
		return nil, err
	}
	if !isHead && report.ReportedBy != acc.ID {
		refusal := audit.By(acc.ID, "access.denied").Denied()
		refusal.OccurredAt = f.Now()
		if err := refusal.On("incident_report", report.ID).Record(ctx, f.DB); err != nil {
			return nil, err
		}
		return nil, rbac.ErrForbidden
	}
	return rest.OK(incidentBody{toDTO(report, isHead)})
}

func toDTO(r *ent.IncidentReport, mayReview bool) IncidentDTO {
	return IncidentDTO{
		ID: r.ID, OccurredAt: r.OccurredAt, Place: r.Place, Description: r.Description, Assessment: string(r.Assessment),
		Level: string(r.Level), AffectedPerson: r.AffectedPerson, AffectedCondition: r.AffectedCondition, FirstAid: r.FirstAid,
		IsPatientTold: r.IsPatientTold, IsFamilyTold: r.IsFamilyTold, Witnesses: r.Witnesses,
		ReportedBy: care.ToAccountRef(r.Edges.Reporter), ReportedAt: r.CreatedAt, IncidentGroup: r.IncidentGroup,
		CauseGroup: r.CauseGroup, Prevention: r.Prevention, PreventionDueOn: *care.Day(&r.PreventionDueOn),
		PreventionRecordedAt: r.PreventionRecordedAt, MayReview: mayReview,
	}
}
