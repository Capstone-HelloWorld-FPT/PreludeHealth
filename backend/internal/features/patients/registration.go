package patients

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/patient"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type Details struct {
	FirstName     string  `json:"first_name" minLength:"1" maxLength:"100"`
	MiddleName    *string `json:"middle_name,omitempty" nullable:"true" maxLength:"100"`
	LastName      string  `json:"last_name" minLength:"1" maxLength:"100"`
	DateOfBirth   string  `json:"date_of_birth" format:"date"`
	BiologicalSex string  `json:"biological_sex" enum:"male,female,intersex"`
	Phone         *string `json:"phone,omitempty" nullable:"true" maxLength:"20"`
	ContactName   *string `json:"contact_name,omitempty" nullable:"true" maxLength:"200" doc:"Who came along with a patient who can't decide, or may not be able to"`
	ContactKind   string  `json:"contact_kind,omitempty" enum:"relative,volunteer" default:"relative" doc:"A relative signs for now. A volunteer is only somebody to phone"`
	UsesApp       bool    `json:"uses_app" doc:"They agreed to use the application"`
	AccountEmail  *string `json:"account_email,omitempty" nullable:"true" maxLength:"255" doc:"Links the account with this email, or makes one and emails its owner a link. Left out keeps the link as it is"`
}

var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

func trimmed(text *string) *string {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil
	}
	value := strings.TrimSpace(*text)
	return &value
}

func cleanPhone(phone *string) (*string, error) {
	phone = trimmed(phone)
	if phone == nil {
		return nil, nil
	}
	digits := strings.NewReplacer(" ", "", ".", "", "-", "").Replace(*phone)
	if !phonePattern.MatchString(digits) {
		return nil, rest.Invalid("phone", "Hãy nhập số điện thoại chỉ gồm các chữ số.")
	}
	return &digits, nil
}

// clean trims the details, and says what is wrong with them.
func (f *Feature) clean(d *Details) error {
	d.FirstName, d.LastName = strings.TrimSpace(d.FirstName), strings.TrimSpace(d.LastName)
	d.MiddleName, d.ContactName, d.AccountEmail = trimmed(d.MiddleName), trimmed(d.ContactName), trimmed(d.AccountEmail)
	phone, err := cleanPhone(d.Phone)
	if err != nil {
		return err
	}
	d.Phone = phone
	born := care.ParseDay(d.DateOfBirth)
	switch {
	case d.FirstName == "":
		return rest.Invalid("first_name", "Hãy nhập tên.")
	case d.LastName == "":
		return rest.Invalid("last_name", "Hãy nhập họ.")
	case born.After(f.Today()) || born.Year() < 1900:
		return rest.Invalid("date_of_birth", "Hãy kiểm tra lại ngày sinh.")
	case !d.UsesApp && d.AccountEmail != nil:
		return rest.Invalid("account_email", "Người bệnh cần đồng ý sử dụng ứng dụng trước.")
	}
	return nil
}

type RegisterInput struct {
	Body struct {
		ClientKey uuid.UUID `json:"client_key"`
		Details
	}
}

func (f *Feature) register(ctx context.Context, acc *ent.Account, in *RegisterInput) (*rest.Body[patientBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.PatientsCreate); err != nil {
		return nil, err
	}
	details := &in.Body.Details
	if err := f.clean(details); err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "patient.register", func(db *ent.Client) (uuid.UUID, error) {
		if err := requireNew(ctx, db, details); err != nil {
			return uuid.Nil, err
		}
		create := db.Patient.Create().SetCreatedBy(acc.ID).SetCreatedAt(f.Now())
		invited, err := f.fill(ctx, db, acc, create.Mutation(), details, nil)
		if err != nil {
			return uuid.Nil, err
		}
		p, err := create.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		registered := &control{person: p}
		if err := f.checkAppConsent(nil, registered); err != nil {
			return uuid.Nil, err
		}
		hasNobody := registered.maker(f.Today()).Kind == care.ClinicDecides
		if hasNobody {
			err := f.AskToCall(ctx, db, p.ID, calltask.KindFindRepresentative, care.About{PatientID: p.ID})
			if err != nil {
				return uuid.Nil, err
			}
		}
		if err := f.logChange(ctx, db, acc, p, "patient.registered"); err != nil {
			return uuid.Nil, err
		}
		return p.ID, f.sendFirstLink(ctx, db, invited)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

type UpdateInput struct {
	rest.ID
	Body Details
}

func (f *Feature) update(ctx context.Context, acc *ent.Account, in *UpdateInput) (*rest.Body[patientBody], error) {
	id := in.ID.ID
	p, err := f.DB.Patient.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	editor := care.Party{Relation: care.Staff, Permission: rbac.PatientsUpdate}
	if _, err := f.Require(ctx, acc, p, "patient", id, editor); err != nil {
		return nil, err
	}
	if err := f.clean(&in.Body); err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		p, err := db.Patient.Query().Where(patient.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		update := p.Update()
		invited, err := f.fill(ctx, db, acc, update.Mutation(), &in.Body, p)
		if err != nil {
			return err
		}
		before, err := controlOf(ctx, db, p)
		if err != nil {
			return err
		}
		changed, err := update.Save(ctx)
		if err != nil || isSame(p, changed) {
			return err
		}
		after := &control{changed, before.named, before.assessment}
		if err := f.checkAppConsent(p, after); err != nil {
			return err
		}
		if f.mustBeAssessed(before, after) {
			err := changed.Update().SetCapacityFlaggedAt(f.Now()).SetCapacityFlaggedBy(acc.ID).
				SetCapacityFlagSource(patient.CapacityFlagSourceReception).Exec(ctx)
			if err != nil {
				return err
			}
		}
		if err := f.logChange(ctx, db, acc, changed, "patient.updated"); err != nil {
			return err
		}
		return f.sendFirstLink(ctx, db, invited)
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

func (f *Feature) checkAppConsent(earlier *ent.Patient, now *control) error {
	isNewChoice := now.person.AppAgreedAt != nil && (earlier == nil || earlier.AppAgreedAt == nil)
	if isNewChoice && !now.maker(f.Today()).MayConsentToData {
		return rest.Invalid("uses_app", "Chỉ người bệnh tự quyết được hoặc người đại diện theo pháp luật mới đồng ý dùng ứng dụng được.")
	}
	return nil
}

func (f *Feature) mustBeAssessed(before, after *control) bool {
	today := f.Today()
	if isUnderAge(after.person, today) || after.person.CapacityFlaggedAt != nil {
		return false
	}
	isRelativeNew := hasRelative(after.person) && !hasRelative(before.person)
	wasPending := before.maker(today).IsCapacityPending
	return isRelativeNew || wasPending && !after.maker(today).IsCapacityPending
}

// fill sets every detail. Earlier is the patient before the change, or nil. It returns the account it made, if any, whose
// owner still has to be sent a link.
func (f *Feature) fill(
	ctx context.Context, db *ent.Client, acc *ent.Account, m *ent.PatientMutation, d *Details, earlier *ent.Patient,
) (invited *ent.Account, err error) {
	m.SetFirstName(d.FirstName)
	m.SetLastName(d.LastName)
	m.SetDateOfBirth(care.ParseDay(d.DateOfBirth))
	m.SetBiologicalSex(patient.BiologicalSex(d.BiologicalSex))
	setOrClear(d.MiddleName, m.SetMiddleName, m.ClearMiddleName)
	setOrClear(d.Phone, m.SetPhone, m.ClearPhone)
	setOrClear(d.ContactName, m.SetContactName, m.ClearContactName)
	if d.ContactName == nil {
		m.ClearContactKind()
	} else {
		m.SetContactKind(patient.ContactKind(d.ContactKind))
	}
	if !d.UsesApp {
		m.ClearAppAgreedAt()
	} else if earlier == nil || earlier.AppAgreedAt == nil {
		m.SetAppAgreedAt(f.Now())
	}
	if d.AccountEmail == nil {
		return nil, nil
	}

	if strings.EqualFold(*d.AccountEmail, acc.Email) {
		return nil, rest.Invalid("account_email", "Cần người khác liên kết hồ sơ của chính bạn.")
	}
	if earlier != nil && earlier.AccountID != nil {
		linked, err := db.Account.Get(ctx, *earlier.AccountID)
		if err != nil || strings.EqualFold(linked.Email, *d.AccountEmail) {
			return nil, err
		}
		return nil, rest.Refuse("wrong_state", "Người bệnh này đã liên kết với một tài khoản khác.")
	}
	born, sex := care.ParseDay(d.DateOfBirth), account.BiologicalSex(d.BiologicalSex)
	owner, isNew, err := f.accountFor(ctx, db, acc, auth.NewAccount{
		FirstName: d.FirstName, MiddleName: care.Or0(d.MiddleName), LastName: d.LastName, Email: *d.AccountEmail,
		DateOfBirth: &born, BiologicalSex: &sex,
	})
	if err != nil {
		return nil, err
	}
	isTaken, err := db.Patient.Query().Where(patient.AccountIDEQ(owner.ID)).Exist(ctx)
	if err != nil {
		return nil, err
	}
	if isTaken {
		return nil, rest.Invalid("account_email", "Tài khoản này đã thuộc về người bệnh khác.")
	}
	m.SetAccountID(owner.ID)
	if isNew {
		return owner, nil
	}
	return nil, nil
}

func setOrClear(value *string, set func(string), clear func()) {
	if value == nil {
		clear()
	} else {
		set(*value)
	}
}

func isSame(a, b *ent.Patient) bool {
	return care.PatientName(a) == care.PatientName(b) && equal(a.DateOfBirth, b.DateOfBirth) && equal(a.BiologicalSex, b.BiologicalSex) &&
		equal(a.Phone, b.Phone) && equal(a.ContactName, b.ContactName) && equal(a.ContactKind, b.ContactKind) &&
		equal(a.AppAgreedAt, b.AppAgreedAt) && equal(a.AccountID, b.AccountID)
}

func equal[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// requireNew refuses somebody who is already registered with the same name, birth date and phone number.
func requireNew(ctx context.Context, db *ent.Client, d *Details) error {
	if d.Phone == nil {
		return nil
	}
	sameMiddleName := patient.MiddleNameIsNil()
	if d.MiddleName != nil {
		sameMiddleName = patient.MiddleNameEqualFold(*d.MiddleName)
	}
	same, err := db.Patient.Query().Where(sameMiddleName,
		patient.PhoneEQ(*d.Phone), patient.DateOfBirthEQ(care.ParseDay(d.DateOfBirth)),
		patient.FirstNameEqualFold(d.FirstName), patient.LastNameEqualFold(d.LastName),
	).Exist(ctx)
	if err == nil && same {
		err = rest.Refuse("patient_exists", "Người bệnh này đã được đăng ký. Hãy tìm theo tên hoặc số điện thoại.")
	}
	return err
}

func (f *Feature) logChange(ctx context.Context, db *ent.Client, acc *ent.Account, p *ent.Patient, action string) error {
	entry := audit.By(acc.ID, action).On("patient", p.ID)
	entry.PatientID, entry.OccurredAt = &p.ID, f.Now()
	return entry.Record(ctx, db)
}
