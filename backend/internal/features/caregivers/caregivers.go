// Package caregivers lets a patient, or their legal representative, decide what each relative may see.
package caregivers

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/caregiverlink"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Caregivers"
	rest.Add(grp, tag, "my-caregivers-list", http.MethodGet, "/me/caregivers", "List who may see my record", 200, f.list)
	rest.Add(grp, tag, "my-caregivers-invite", http.MethodPost, "/me/caregiver-invitations", "Make a code for a relative", 201, f.invite)
	rest.Add(grp, tag, "caregiver-invitations-use", http.MethodPost, "/me/caregiver-invitations/redeem", "Ask to be linked with a code", 201, f.redeem)
	rest.Add(grp, tag, "my-caregivers-set", http.MethodPut, "/me/caregivers/{id}", "Approve a relative, or change what they see", 200, f.set)
	rest.Add(grp, tag, "my-caregivers-end", http.MethodDelete, "/me/caregivers/{id}", "Reject or end a link", 204, f.end)
	rest.Add(grp, tag, "my-linked-patients", http.MethodGet, "/me/linked-patients", "List the patients who opened their record to me", 200, f.linked)
	f.registerAccessHistory(grp)
}

type LinkDTO struct {
	ID        uuid.UUID        `json:"id"`
	Caregiver *care.AccountRef `json:"caregiver" doc:"Null until somebody uses the code"`
	Status    string           `json:"status" enum:"invited,pending,active,ended"`
	Groups    []string         `json:"groups"`
	EndsOn    *string          `json:"ends_on" format:"date"`
	CreatedAt time.Time        `json:"created_at"`
}

type linkBody struct {
	Link LinkDTO `json:"link"`
}

type linksBody struct {
	Links []LinkDTO `json:"links" doc:"Those not ended, newest first"`
}

func toDTO(l *ent.CaregiverLink) LinkDTO {
	dto := LinkDTO{ID: l.ID, Status: string(l.Status), Groups: l.Groups, EndsOn: care.Day(l.EndsOn), CreatedAt: l.CreatedAt}
	if l.Edges.Caregiver != nil {
		ref := care.ToAccountRef(l.Edges.Caregiver)
		dto.Caregiver = &ref
	}
	return dto
}

// controlled is the patient whose record the account controls: their own while they decide for themselves, or that of
// the patient they legally represent. A representative the family chose decides about treatment, never about sharing.
func (f *Feature) controlled(ctx context.Context, acc *ent.Account) (*ent.Patient, error) {
	person, err := f.PatientOf(ctx, acc.ID)
	if ent.IsNotFound(err) {
		return nil, rbac.ErrForbidden
	}
	if err != nil {
		return nil, err
	}
	maker, err := f.DecisionMakers.For(ctx, f.DB, person.ID)
	if err != nil {
		return nil, err
	}
	controls := maker.Kind == care.PatientDecides && care.Or0(person.AccountID) == acc.ID
	if maker.Kind == care.RepresentativeDecides && maker.MayConsentToData {
		representative, err := f.DB.Representative.Get(ctx, maker.RepresentativeID)
		if err != nil {
			return nil, err
		}
		controls = care.Or0(representative.AccountID) == acc.ID
	}
	if controls {
		controls, err = f.Consents.UsesApp(ctx, f.DB, person.ID)
		if err != nil {
			return nil, err
		}
	}
	if !controls {
		return nil, f.Refuse(ctx, acc, person, "patient", person.ID)
	}
	return person, nil
}

func (f *Feature) requireSharing(ctx context.Context, patientID uuid.UUID) error {
	agreed, err := f.Consents.Agrees(ctx, f.DB, patientID, care.SharingPurpose)
	if err != nil {
		return err
	}
	if !agreed {
		return rest.Refuse("sharing_not_agreed", "Người bệnh cần đồng ý chia sẻ dữ liệu cho người nhà trước.")
	}
	return nil
}

func (f *Feature) record(ctx context.Context, db *ent.Client, acc *ent.Account, action string, l *ent.CaregiverLink, details map[string]any) error {
	entry := audit.By(acc.ID, action).With(details)
	entry.PatientID, entry.OccurredAt = &l.PatientID, f.Now()
	return entry.On("caregiver_link", l.ID).Record(ctx, db)
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[linksBody], error) {
	person, err := f.controlled(ctx, acc)
	if err != nil {
		return nil, err
	}
	rows, err := f.DB.CaregiverLink.Query().
		Where(caregiverlink.PatientIDEQ(person.ID), caregiverlink.StatusNEQ(caregiverlink.StatusEnded)).
		Order(ent.Desc(caregiverlink.FieldCreatedAt, caregiverlink.FieldID)).WithCaregiver().All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]LinkDTO, len(rows))
	for i, row := range rows {
		out[i] = toDTO(row)
	}
	return rest.OK(linksBody{out})
}

type LinkedPatientDTO struct {
	Patient care.PatientRef `json:"patient"`
	Groups  []care.Group    `json:"groups" doc:"Empty while the patient doesn't agree to share"`
}

type linkedBody struct {
	Patients []LinkedPatientDTO `json:"patients"`
}

func (f *Feature) linked(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[linkedBody], error) {
	links, err := f.Caregivers.LinksOf(ctx, f.DB, acc.ID)
	if err != nil {
		return nil, err
	}
	out := []LinkedPatientDTO{}
	for _, link := range links {
		person, err := f.DB.Patient.Get(ctx, link.PatientID)
		if err != nil {
			return nil, err
		}
		groups := link.Groups
		if groups == nil {
			groups = []care.Group{}
		}
		out = append(out, LinkedPatientDTO{Patient: care.ToPatientRef(person), Groups: groups})
	}
	return rest.OK(linkedBody{out})
}
