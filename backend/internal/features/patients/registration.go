package patients

import (
	"context"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/patient"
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
	ContactName   *string `json:"contact_name,omitempty" nullable:"true" maxLength:"200" doc:"Only when a relative signs for now. Required under 18"`
	UsesApp       bool    `json:"uses_app" doc:"They agreed to use the application"`
	AccountEmail  *string `json:"account_email,omitempty" nullable:"true" maxLength:"255" doc:"Links the account they already have. Left out keeps the link as it is"`
}

var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

func trimmed(text *string) *string {
	if text == nil || strings.TrimSpace(*text) == "" {
		return nil
	}
	value := strings.TrimSpace(*text)
	return &value
}

// clean trims the details, and says what is wrong with them.
func (f *Feature) clean(d *Details) error {
	d.FirstName, d.LastName = strings.TrimSpace(d.FirstName), strings.TrimSpace(d.LastName)
	d.MiddleName, d.ContactName, d.AccountEmail = trimmed(d.MiddleName), trimmed(d.ContactName), trimmed(d.AccountEmail)
	if d.Phone = trimmed(d.Phone); d.Phone != nil {
		*d.Phone = strings.NewReplacer(" ", "", ".", "", "-", "").Replace(*d.Phone)
	}
	born := care.ParseDay(d.DateOfBirth)
	switch {
	case d.FirstName == "":
		return rest.Invalid("first_name", "Hãy nhập tên.")
	case d.LastName == "":
		return rest.Invalid("last_name", "Hãy nhập họ.")
	case born.After(f.Today()) || born.Year() < 1900:
		return rest.Invalid("date_of_birth", "Hãy kiểm tra lại ngày sinh.")
	case d.Phone != nil && !phonePattern.MatchString(*d.Phone):
		return rest.Invalid("phone", "Hãy nhập số điện thoại chỉ gồm các chữ số.")
	case d.ContactName == nil && born.AddDate(18, 0, 0).After(f.Today()):
		return rest.Invalid("contact_name", "Người bệnh dưới 18 tuổi cần có người ký thay.")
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
		if err := f.fill(ctx, db, acc, create.Mutation(), details, nil); err != nil {
			return uuid.Nil, err
		}
		p, err := create.Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		return p.ID, f.logChange(ctx, db, acc, p, "patient.registered")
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
		if err := f.fill(ctx, db, acc, update.Mutation(), &in.Body, p); err != nil {
			return err
		}
		changed, err := update.Save(ctx)
		if err != nil || isSame(p, changed) {
			return err
		}
		return f.logChange(ctx, db, acc, changed, "patient.updated")
	})
	if err != nil {
		return nil, err
	}
	return f.show(ctx, id)
}

// fill sets every detail. Earlier is the patient before the change, or nil.
func (f *Feature) fill(
	ctx context.Context, db *ent.Client, acc *ent.Account, m *ent.PatientMutation, d *Details, earlier *ent.Patient,
) error {
	m.SetFirstName(d.FirstName)
	m.SetLastName(d.LastName)
	m.SetDateOfBirth(care.ParseDay(d.DateOfBirth))
	m.SetBiologicalSex(patient.BiologicalSex(d.BiologicalSex))
	setOrClear(d.MiddleName, m.SetMiddleName, m.ClearMiddleName)
	setOrClear(d.Phone, m.SetPhone, m.ClearPhone)
	setOrClear(d.ContactName, m.SetContactName, m.ClearContactName)
	if !d.UsesApp {
		m.ClearAppAgreedAt()
	} else if earlier == nil || earlier.AppAgreedAt == nil {
		m.SetAppAgreedAt(f.Now())
	}
	if d.AccountEmail == nil {
		return nil
	}

	// Without a confirmed email, somebody else could have signed up with the patient's address.
	owner, err := db.Account.Query().Where(
		account.EmailEQ(strings.ToLower(*d.AccountEmail)), account.EmailVerifiedAtNotNil(), account.StatusEQ(account.StatusActive),
	).Only(ctx)
	if ent.IsNotFound(err) {
		return rest.Invalid("account_email", "Không tìm thấy tài khoản có email đã xác minh này.")
	}
	if err != nil {
		return err
	}
	if owner.ID == acc.ID {
		return rest.Invalid("account_email", "Cần người khác liên kết hồ sơ của chính bạn.")
	}
	if earlier != nil && earlier.AccountID != nil {
		if *earlier.AccountID == owner.ID {
			return nil
		}
		return rest.Refuse("wrong_state", "Người bệnh này đã liên kết với một tài khoản khác.")
	}
	isTaken, err := db.Patient.Query().Where(patient.AccountIDEQ(owner.ID)).Exist(ctx)
	if err != nil {
		return err
	}
	if isTaken {
		return rest.Invalid("account_email", "Tài khoản này đã thuộc về người bệnh khác.")
	}
	m.SetAccountID(owner.ID)
	return nil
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
		equal(a.Phone, b.Phone) && equal(a.ContactName, b.ContactName) && equal(a.AppAgreedAt, b.AppAgreedAt) && equal(a.AccountID, b.AccountID)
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
