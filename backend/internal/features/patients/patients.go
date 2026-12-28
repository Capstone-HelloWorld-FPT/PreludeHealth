// Package patients registers people at the clinic, keeps their contact details, and opens their treatment. It holds no
// medical information.
package patients

import (
	"context"
	"net/http"
	"strings"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/episodeclosure"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Patients"
	rest.Add(grp, tag, "patients-list", http.MethodGet, "/patients", "Find patients", 200, f.list)
	rest.Add(grp, tag, "patients-register", http.MethodPost, "/patients", "Register a patient", 201, f.register)
	rest.Add(grp, tag, "patients-get", http.MethodGet, "/patients/{id}", "Show a patient's details", 200, f.get)
	rest.Add(grp, tag, "patients-update", http.MethodPut, "/patients/{id}", "Correct a patient's details", 200, f.update)
	rest.Add(grp, tag, "episodes-open", http.MethodPost, "/patients/{id}/episodes", "Start treatment with a main doctor", 201, f.openEpisode)
	rest.Add(grp, tag, "doctors-list", http.MethodGet, "/doctors", "List doctors and how many patients they have", 200, f.listDoctors)
}

type EpisodeDTO struct {
	ID         uuid.UUID  `json:"id"`
	Status     string     `json:"status" enum:"admitted,discharged,cancelled"`
	AdmittedAt time.Time  `json:"admitted_at"`
	ClosedAt   *time.Time `json:"closed_at"`
	// Both stop the bookings.
	HospitalizedAt *time.Time `json:"hospitalized_at" doc:"Set while a hospital stay interrupts the treatment"`
	IsClosing      bool       `json:"is_closing" doc:"Whether the treatment is about to end"`

	Doctor *care.AccountRef `json:"doctor" doc:"The main doctor now"`
}

type PatientDTO struct {
	care.PatientRef
	FirstName     string       `json:"first_name"`
	MiddleName    *string      `json:"middle_name"`
	LastName      string       `json:"last_name"`
	BiologicalSex *string      `json:"biological_sex" enum:"male,female,intersex"`
	Phone         *string      `json:"phone"`
	ContactName   *string      `json:"contact_name" doc:"The relative who signs until a doctor has assessed whether the patient can decide"`
	UsesApp       bool         `json:"uses_app" doc:"Whether they agreed to use the application"`
	HasAccount    bool         `json:"has_account"`
	Episodes      []EpisodeDTO `json:"episodes" doc:"Newest first"`
}

func withEpisodes(q *ent.PatientQuery) *ent.PatientQuery {
	return q.WithEpisodes(func(q *ent.TreatmentEpisodeQuery) {
		q.Order(ent.Desc(treatmentepisode.FieldID)).WithAssignments(func(q *ent.AssignmentQuery) {
			q.Where(isMainDoctor).WithDoctor()
		}).WithClosures(func(q *ent.EpisodeClosureQuery) {
			q.Where(episodeclosure.StatusIn(episodeclosure.StatusPending, episodeclosure.StatusApproved))
		})
	})
}

func toDTO(p *ent.Patient) PatientDTO {
	dto := PatientDTO{
		PatientRef: care.ToPatientRef(p), FirstName: p.FirstName, MiddleName: p.MiddleName, LastName: p.LastName,
		BiologicalSex: (*string)(p.BiologicalSex), Phone: p.Phone, ContactName: p.ContactName,
		UsesApp: p.AppAgreedAt != nil, HasAccount: p.AccountID != nil, Episodes: make([]EpisodeDTO, len(p.Edges.Episodes)),
	}
	for i, e := range p.Edges.Episodes {
		dto.Episodes[i] = EpisodeDTO{ID: e.ID, Status: string(e.Status), AdmittedAt: e.AdmittedAt, ClosedAt: e.ClosedAt,
			HospitalizedAt: e.HospitalizedAt, IsClosing: len(e.Edges.Closures) > 0}
		for _, a := range e.Edges.Assignments {
			ref := care.ToAccountRef(a.Edges.Doctor)
			dto.Episodes[i].Doctor = &ref
		}
	}
	return dto
}

type ListInput struct {
	rest.Page
	Query string `query:"q" maxLength:"100" doc:"Part of a name or a phone number"`
}

type patientsBody struct {
	Patients   []PatientDTO `json:"patients" doc:"Newest first"`
	NextCursor *string      `json:"next_cursor"`
}

// list shows everybody to whoever may see patients, and to those who treat them their own patients.
func (f *Feature) list(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[patientsBody], error) {
	query := withEpisodes(f.DB.Patient.Query()).Order(ent.Desc(patient.FieldID)).Limit(in.Limit + 1)
	seesAll, err := f.Holds(ctx, acc, rbac.PatientsView)
	if err != nil {
		return nil, err
	}
	if !seesAll {
		if err := f.RequirePermission(ctx, acc, rbac.RoadmapsView); err != nil {
			return nil, err
		}
		query.Where(patient.HasEpisodesWith(treatmentepisode.Or(care.TreatsAsDoctor(acc.ID), care.TreatsAsTherapist(acc.ID))))
	} else if err := f.LogListView(ctx, acc, "patients"); err != nil {
		return nil, err
	}
	query.Where(care.NotOwn(acc.ID))
	// Every word must be in the name or the phone number.
	for _, word := range strings.Fields(in.Query) {
		query.Where(func(s *sql.Selector) {
			name := "concat_ws(' ', " + s.C(patient.FieldFirstName) + ", " + s.C(patient.FieldMiddleName) + ", " + s.C(patient.FieldLastName) + ")"
			s.Where(sql.Or(
				sql.P(func(b *sql.Builder) {
					b.WriteString("strpos(lower(" + name + "), lower(").Arg(word).WriteString(")) > 0")
				}),
				sql.Contains(s.C(patient.FieldPhone), word),
			))
		})
	}
	if cursor, ok := in.After(); ok {
		query.Where(patient.IDLT(cursor))
	}
	rows, err := query.All(ctx)
	if err != nil {
		return nil, err
	}
	rows, next := rest.Take(in.Page, rows, func(p *ent.Patient) uuid.UUID { return p.ID })
	out := make([]PatientDTO, len(rows))
	for i, p := range rows {
		out[i] = toDTO(p)
	}
	return rest.OK(patientsBody{out, next})
}

type patientBody struct {
	Patient PatientDTO `json:"patient"`
}

func (f *Feature) get(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[patientBody], error) {
	p, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, p, "patient", p.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Therapist, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringTherapist, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.PatientsView})
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, &care.Case{Patient: p}, "patient", p.ID); err != nil {
		return nil, err
	}
	return f.show(ctx, p.ID)
}

func (f *Feature) show(ctx context.Context, id uuid.UUID) (*rest.Body[patientBody], error) {
	p, err := withEpisodes(f.DB.Patient.Query().Where(patient.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, err
	}
	return rest.OK(patientBody{toDTO(p)})
}
