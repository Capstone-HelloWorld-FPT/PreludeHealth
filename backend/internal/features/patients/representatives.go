package patients

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/representative"
	"preludehealth/backend/ent/upload"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type RepresentativeDTO struct {
	ID               uuid.UUID  `json:"id"`
	Kind             *string    `json:"kind" enum:"patient_chosen,family_chosen,legal,organization" doc:"Nothing for somebody from before it was asked for"`
	PaperKind        *string    `json:"paper_kind" enum:"patient_letter,family_letter,power_of_attorney,birth_certificate,guardianship_decision,court_decision,organization_letter"`
	FullName         string     `json:"full_name"`
	Relationship     *string    `json:"relationship"`
	OrganizationName *string    `json:"organization_name"`
	DateOfBirth      *string    `json:"date_of_birth" format:"date"`
	Phone            *string    `json:"phone"`
	HasAccount       bool       `json:"has_account"`
	HasPapers        bool       `json:"has_papers"`
	CreatedAt        time.Time  `json:"created_at"`
	EndedAt          *time.Time `json:"ended_at"`
	EndReason        *string    `json:"end_reason" enum:"replaced,patient_decides,stopped"`
}

func toRepresentativeDTO(r *ent.Representative) RepresentativeDTO {
	return RepresentativeDTO{
		ID: r.ID, Kind: (*string)(r.Kind), PaperKind: (*string)(r.PaperKind), FullName: r.FullName,
		Relationship: r.Relationship, OrganizationName: r.OrganizationName, DateOfBirth: care.Day(r.DateOfBirth), Phone: r.Phone,
		HasAccount: r.AccountID != nil, HasPapers: r.PaperFileID != nil, CreatedAt: r.CreatedAt,
		EndedAt: r.EndedAt, EndReason: (*string)(r.EndReason),
	}
}

type representativesBody struct {
	Representatives []RepresentativeDTO `json:"representatives" doc:"Newest first"`
}

type representativeBody struct {
	Representative RepresentativeDTO `json:"representative"`
}

func (f *Feature) listRepresentatives(ctx context.Context, acc *ent.Account, in *rest.ID) (*rest.Body[representativesBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID)
	if err != nil {
		return nil, err
	}
	actor, err := f.Require(ctx, acc, person, "patient", in.ID,
		care.Party{Relation: care.MainDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.CoveringDoctor, Permission: rbac.RoadmapsView},
		care.Party{Relation: care.Staff, Permission: rbac.RoadmapsViewAll},
		care.Party{Relation: care.Staff, Permission: rbac.PatientsView})
	if err != nil {
		return nil, err
	}
	if err := f.LogView(ctx, actor, &care.Case{Patient: person}, "patient", in.ID); err != nil {
		return nil, err
	}
	rows, err := f.DB.Representative.Query().Where(representative.PatientIDEQ(in.ID)).
		Order(ent.Desc(representative.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	representatives := make([]RepresentativeDTO, len(rows))
	for i, row := range rows {
		representatives[i] = toRepresentativeDTO(row)
	}
	return rest.OK(representativesBody{representatives})
}

type AssignRepresentativeInput struct {
	rest.ID
	Body struct {
		ClientKey        uuid.UUID  `json:"client_key"`
		ReplacesID       *uuid.UUID `json:"replaces_id,omitempty" nullable:"true" doc:"The representative now, who stays until this one is saved"`
		Kind             string     `json:"kind" enum:"patient_chosen,family_chosen,legal,organization"`
		PaperKind        string     `json:"paper_kind" enum:"patient_letter,family_letter,power_of_attorney,birth_certificate,guardianship_decision,court_decision,organization_letter"`
		FullName         string     `json:"full_name" minLength:"1" maxLength:"200" pattern:"\\S"`
		DateOfBirth      string     `json:"date_of_birth" format:"date"`
		Phone            *string    `json:"phone,omitempty" nullable:"true" maxLength:"20"`
		Relationship     *string    `json:"relationship,omitempty" nullable:"true" maxLength:"100" doc:"Required for somebody the family chose"`
		OrganizationName *string    `json:"organization_name,omitempty" nullable:"true" maxLength:"200" doc:"Required for an organization"`
		PaperFileID      uuid.UUID  `json:"paper_file_id" doc:"From /representative-paper-files"`
		IdentityFileID   uuid.UUID  `json:"identity_file_id" doc:"From /identity-paper-files"`
		IsFullyCapable   bool       `json:"is_fully_capable" doc:"They can decide for themselves"`
		HasConfirmed     bool       `json:"has_confirmed" doc:"They agreed to represent the patient"`
		AccountEmail     *string    `json:"account_email,omitempty" nullable:"true" maxLength:"255" doc:"Links the account with this email, or makes one and emails its owner a link"`
	}
}

func (f *Feature) checkRepresentative(in *AssignRepresentativeInput) error {
	body := &in.Body
	body.FullName, body.Relationship = strings.TrimSpace(body.FullName), trimmed(body.Relationship)
	body.OrganizationName, body.AccountEmail = trimmed(body.OrganizationName), trimmed(body.AccountEmail)
	phone, err := cleanPhone(body.Phone)
	if err != nil {
		return err
	}
	body.Phone = phone

	born := care.ParseDay(body.DateOfBirth)
	kind := representative.Kind(body.Kind)
	switch {
	case born.Year() < 1900 || f.Today().Before(born.AddDate(18, 0, 0)):
		return rest.Invalid("date_of_birth", "Người đại diện phải đủ 18 tuổi.")
	case !body.IsFullyCapable:
		return rest.Invalid("is_fully_capable", "Người đại diện phải có đủ năng lực hành vi dân sự.")
	case !body.HasConfirmed:
		return rest.Invalid("has_confirmed", "Người đại diện cần xác nhận đồng ý.")
	case kind == representative.KindFamilyChosen && body.Relationship == nil:
		return rest.Invalid("relationship", "Hãy ghi quan hệ với người bệnh.")
	case kind == representative.KindOrganization && body.OrganizationName == nil:
		return rest.Invalid("organization_name", "Hãy ghi tên tổ chức.")
	}
	return nil
}

func (f *Feature) assignRepresentative(
	ctx context.Context, acc *ent.Account, in *AssignRepresentativeInput,
) (*rest.Body[representativeBody], error) {
	person, err := f.DB.Patient.Get(ctx, in.ID.ID)
	if err != nil {
		return nil, err
	}
	editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
	actor, err := f.Require(ctx, acc, person, "patient", person.ID, editor)
	if err != nil {
		return nil, err
	}
	if err := f.checkRepresentative(in); err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "representative.assign", func(db *ent.Client) (uuid.UUID, error) {
		return f.storeRepresentative(ctx, db, actor, &care.Case{Patient: person}, in)
	})
	if err != nil {
		return nil, err
	}
	return f.showRepresentative(ctx, id)
}

func (f *Feature) storeRepresentative(
	ctx context.Context, db *ent.Client, actor care.Actor, cs *care.Case, in *AssignRepresentativeInput,
) (uuid.UUID, error) {
	body := &in.Body
	control, err := f.lockControl(ctx, db, cs)
	if err != nil {
		return uuid.Nil, err
	}
	var currentID uuid.UUID
	if control.named != nil {
		currentID = control.named.ID
	}
	if currentID != care.Or0(body.ReplacesID) {
		return uuid.Nil, rest.Refuse("representative_changed", "Người đại diện vừa được đổi. Hãy tải lại.")
	}
	kind, paper := representative.Kind(body.Kind), representative.PaperKind(body.PaperKind)
	isChild := isUnderAge(cs.Patient, f.Today())
	if err := checkPapers(kind, paper, isChild); err != nil {
		return uuid.Nil, err
	}
	if isChosenByOthers(kind) && control.maker(f.Today()).Kind == care.PatientDecides {
		return uuid.Nil, rest.Refuse("patient_decides", "Người bệnh đang tự quyết được nên người khác chưa chọn người đại diện thay được.")
	}
	for field, file := range map[string]struct {
		id   uuid.UUID
		kind upload.Kind
	}{
		"paper_file_id":    {body.PaperFileID, upload.KindRepresentativePaper},
		"identity_file_id": {body.IdentityFileID, upload.KindIdentityPaper},
	} {
		isUsable, err := f.Files.IsUsable(ctx, db, file.id, string(file.kind), actor.Account.ID)
		if err != nil {
			return uuid.Nil, err
		}
		if !isUsable {
			return uuid.Nil, rest.Invalid(field, "Hãy đính kèm ảnh giấy tờ.")
		}
	}

	create := db.Representative.Create().SetPatientID(cs.Patient.ID).SetKind(kind).SetPaperKind(paper).
		SetFullName(body.FullName).SetDateOfBirth(care.ParseDay(body.DateOfBirth)).SetNillablePhone(body.Phone).
		SetNillableRelationship(body.Relationship).SetNillableOrganizationName(body.OrganizationName).
		SetPaperFileID(body.PaperFileID).SetIdentityFileID(body.IdentityFileID).
		SetCreatedBy(actor.Account.ID).SetCreatedAt(f.Now())
	var invited *ent.Account
	if body.AccountEmail != nil {
		born := care.ParseDay(body.DateOfBirth)
		who := auth.NewAccount{Email: *body.AccountEmail, DateOfBirth: &born}
		// Vietnamese names start with the family name.
		names := strings.Fields(body.FullName)
		who.LastName, who.FirstName = names[0], names[len(names)-1]
		if len(names) > 2 {
			who.MiddleName = strings.Join(names[1:len(names)-1], " ")
		}
		owner, isNew, err := f.accountFor(ctx, db, actor.Account, who)
		if err != nil {
			return uuid.Nil, err
		}
		if isNew {
			invited = owner
		}
		if owner.ID == actor.Account.ID {
			return uuid.Nil, rest.Invalid("account_email", "Cần người khác ghi nhận khi chính bạn là người đại diện.")
		}
		if owner.ID == care.Or0(cs.Patient.AccountID) {
			return uuid.Nil, rest.Invalid("account_email", "Đây là tài khoản của chính người bệnh.")
		}
		create.SetAccountID(owner.ID)
	}
	before := control.maker(f.Today())
	if control.named != nil {
		err := f.endRepresentative(ctx, db, actor, cs, control.named, representative.EndReasonReplaced)
		if err != nil {
			return uuid.Nil, err
		}
	}
	if control.named, err = create.Save(ctx); err != nil {
		return uuid.Nil, err
	}
	if err := f.Log(ctx, db, actor, cs, "representative.assigned", "representative", control.named.ID); err != nil {
		return uuid.Nil, err
	}
	if err := f.followUp(ctx, db, actor, cs, before, control.maker(f.Today())); err != nil {
		return uuid.Nil, err
	}
	if err := f.tellRepresentativeChanged(ctx, db, cs); err != nil {
		return uuid.Nil, err
	}
	return control.named.ID, f.sendFirstLink(ctx, db, invited)
}

type StopRepresentativeInput struct {
	rest.ID
	Body struct {
		Reason string `json:"reason" minLength:"1" maxLength:"1000" pattern:"\\S"`
	}
}

func (f *Feature) stopRepresentative(
	ctx context.Context, acc *ent.Account, in *StopRepresentativeInput,
) (*rest.Body[representativeBody], error) {
	id := in.ID.ID
	row, err := f.DB.Representative.Query().Where(representative.IDEQ(id)).WithPatient().Only(ctx)
	if err != nil {
		return nil, err
	}
	editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
	actor, err := f.Require(ctx, acc, row.Edges.Patient, "representative", id, editor)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		cs := &care.Case{Patient: row.Edges.Patient}
		control, err := f.lockControl(ctx, db, cs)
		if err != nil {
			return err
		}
		if control.named == nil || control.named.ID != id {
			ended, err := db.Representative.Get(ctx, id)
			if err != nil {
				return err
			}
			isRepeated := care.Or0(ended.EndReason) == representative.EndReasonStopped
			if isRepeated {
				return nil
			}
			return rest.Refuse("wrong_state", "Người đại diện này đã hết vai trò.")
		}
		before := control.maker(f.Today())
		err = control.named.Update().SetEndNote(strings.TrimSpace(in.Body.Reason)).Exec(ctx)
		if err != nil {
			return err
		}
		if err := f.endRepresentative(ctx, db, actor, cs, control.named, representative.EndReasonStopped); err != nil {
			return err
		}
		control.named = nil
		if err := f.followUp(ctx, db, actor, cs, before, control.maker(f.Today())); err != nil {
			return err
		}
		return f.tellRepresentativeChanged(ctx, db, cs)
	})
	if err != nil {
		return nil, err
	}
	return f.showRepresentative(ctx, id)
}

func (f *Feature) showRepresentative(ctx context.Context, id uuid.UUID) (*rest.Body[representativeBody], error) {
	row, err := f.DB.Representative.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	return rest.OK(representativeBody{toRepresentativeDTO(row)})
}
