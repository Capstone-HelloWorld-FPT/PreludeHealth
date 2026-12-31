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
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/treatmentepisode"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
	Passwords *auth.PasswordLinks
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Patients"
	rest.Add(grp, tag, "patients-list", http.MethodGet, "/patients", "Find patients", 200, f.list)
	rest.Add(grp, tag, "patients-register", http.MethodPost, "/patients", "Register a patient", 201, f.register)
	rest.Add(grp, tag, "patients-get", http.MethodGet, "/patients/{id}", "Show a patient's details", 200, f.get)
	rest.Add(grp, tag, "patients-update", http.MethodPut, "/patients/{id}", "Correct a patient's details", 200, f.update)
	rest.Add(grp, tag, "patients-training-address", http.MethodPut, "/patients/{id}/training-address", "Set where the patient exercises", 200, f.setTrainingAddress)
	rest.Add(grp, tag, "capacity-flag", http.MethodPut, "/patients/{id}/capacity-flag", "Ask a doctor whether the patient can decide", 200, f.flagCapacity)
	rest.Add(grp, tag, "capacity-assessments-record", http.MethodPost, "/patients/{id}/capacity-assessments", "Record whether the patient can decide", 201, f.assessCapacity)
	rest.Add(grp, tag, "capacity-assessments-list", http.MethodGet, "/patients/{id}/capacity-assessments", "List the assessments of whether the patient can decide", 200, f.listCapacityAssessments)
	rest.Add(grp, tag, "representatives-list", http.MethodGet, "/patients/{id}/representatives", "List who decides, or decided, for the patient", 200, f.listRepresentatives)
	rest.Add(grp, tag, "representatives-assign", http.MethodPost, "/patients/{id}/representatives", "Assign a representative, in place of the one now", 201, f.assignRepresentative)
	rest.Add(grp, tag, "representatives-stop", http.MethodPut, "/representatives/{id}/ending", "End the role of a representative", 200, f.stopRepresentative)
	rest.Add(grp, tag, "patient-password-link-send", http.MethodPost, "/patients/{id}/password-links", "Email the patient a link to set the first password, or a new one", 204, f.sendPatientLink)
	rest.Add(grp, tag, "representative-password-link-send", http.MethodPost, "/representatives/{id}/password-links", "Email the representative a link to set the first password, or a new one", 204, f.sendRepresentativeLink)
	rest.Add(grp, tag, "patient-email-change", http.MethodPost, "/patients/{id}/email-changes", "Email a new address the link that makes it the patient's sign-in email", 204, f.changePatientEmail)
	rest.Add(grp, tag, "representative-email-change", http.MethodPost, "/representatives/{id}/email-changes", "Email a new address the link that makes it the representative's sign-in email", 204, f.changeRepresentativeEmail)
	rest.Add(grp, tag, "caregiver-invitations-create", http.MethodPost, "/caregiver-invitations", "Make a code with which one relative signs up", 201, f.inviteCaregiver)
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
	Continues      *uuid.UUID `json:"continues_episode_id" doc:"The treatment this one goes on from"`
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
	ContactKind   *string      `json:"contact_kind" enum:"relative,volunteer" doc:"A volunteer never decides. Nothing means a relative"`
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
		ContactKind: (*string)(p.ContactKind),
		UsesApp:     p.AppAgreedAt != nil, HasAccount: p.AccountID != nil, Episodes: make([]EpisodeDTO, len(p.Edges.Episodes)),
	}
	for i, e := range p.Edges.Episodes {
		dto.Episodes[i] = EpisodeDTO{ID: e.ID, Status: string(e.Status), AdmittedAt: e.AdmittedAt, ClosedAt: e.ClosedAt,
			HospitalizedAt: e.HospitalizedAt, Continues: e.ContinuesEpisodeID, IsClosing: len(e.Edges.Closures) > 0}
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

type DecisionMakerDTO struct {
	Kind              string  `json:"kind" enum:"patient,representative,temporary_signer,clinic,nobody" doc:"nobody until a doctor has assessed the patient"`
	Name              *string `json:"name" doc:"Nothing for the clinic and nobody"`
	IsCapacityPending bool    `json:"is_capacity_pending" doc:"Whether a doctor has to assess the patient before examining them"`
	MayConsentToData  bool    `json:"may_consent_to_data" doc:"Whether they decide about the use of the patient's data as well"`
	Relationship      *string `json:"relationship,omitempty" doc:"Of a representative. Only for whoever sees every patient"`
	Phone             *string `json:"phone,omitempty" doc:"Of a representative. Only for whoever sees every patient"`
}

type PatientDetailDTO struct {
	PatientDTO
	IsAwaitingActivation bool    `json:"is_awaiting_activation" doc:"The clinic made their account, and they have set no password yet"`
	AccountEmail         *string `json:"account_email,omitempty" doc:"What they sign in with. Only for whoever sees every patient"`

	DecisionMaker DecisionMakerDTO     `json:"decision_maker" doc:"Who decides about the treatment now"`
	Appointments  *AppointmentNotesDTO `json:"appointments,omitempty" doc:"Only for whoever sees every patient"`
}

type patientBody struct {
	Patient PatientDetailDTO `json:"patient"`
}

func (f *Feature) get(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[patientBody], error) {
	p, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, p, "patient", p.ID, care.RecordOpeners...)
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, &care.Case{Patient: p}, "patient", p.ID); err != nil {
		return nil, err
	}
	shown, err := f.show(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	seesAll, err := f.Holds(ctx, acc, rbac.PatientsView)
	if err != nil {
		return nil, err
	}
	if seesAll {
		if err := f.addAdministrativeFacts(ctx, &shown.Body.Patient); err != nil {
			return nil, err
		}
	}
	return shown, nil
}

func (f *Feature) addAdministrativeFacts(ctx context.Context, shown *PatientDetailDTO) error {
	if shown.DecisionMaker.Kind == string(care.RepresentativeDecides) {
		named, err := f.DB.Representative.Query().
			Where(representative.PatientIDEQ(shown.ID), representative.EndedAtIsNil()).Only(ctx)
		if err != nil {
			return err
		}
		shown.DecisionMaker.Relationship, shown.DecisionMaker.Phone = named.Relationship, named.Phone
	}
	owner, err := f.DB.Patient.Query().Where(patient.IDEQ(shown.ID)).QueryAccount().Only(ctx)
	if err != nil && !ent.IsNotFound(err) {
		return err
	}
	if owner != nil {
		shown.AccountEmail = &owner.Email
	}
	shown.Appointments, err = f.appointmentsOf(ctx, shown.ID)
	return err
}

func (f *Feature) show(ctx context.Context, id uuid.UUID) (*rest.Body[patientBody], error) {
	p, err := withEpisodes(f.DB.Patient.Query().Where(patient.IDEQ(id))).Only(ctx)
	if err != nil {
		return nil, err
	}
	maker, err := f.DecisionMakers.For(ctx, f.DB, id)
	if err != nil {
		return nil, err
	}
	dto := DecisionMakerDTO{
		Kind: string(maker.Kind), IsCapacityPending: maker.IsCapacityPending, MayConsentToData: maker.MayConsentToData,
	}
	switch maker.Kind {
	case care.PatientDecides:
		name := care.PatientName(p)
		dto.Name = &name
	case care.TemporarySignerDecides:
		dto.Name = p.ContactName
	case care.RepresentativeDecides:
		named, err := f.DB.Representative.Get(ctx, maker.RepresentativeID)
		if err != nil {
			return nil, err
		}
		dto.Name = &named.FullName
	}
	shown := PatientDetailDTO{PatientDTO: toDTO(p), DecisionMaker: dto}
	if p.AccountID != nil {
		if shown.IsAwaitingActivation, err = auth.IsAwaitingActivation(ctx, f.DB, *p.AccountID); err != nil {
			return nil, err
		}
	}
	return rest.OK(patientBody{shown})
}
