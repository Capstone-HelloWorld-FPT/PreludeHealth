package staffing

import (
	"context"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/assignment"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type AccountID struct {
	Account int64 `path:"account"`
}

// ClinicRole is what an account is in the clinic. Its permissions are given separately.
type ClinicRole struct {
	MaxPatients      *int     `json:"max_patients" nullable:"true" minimum:"0" maximum:"1000" doc:"How many patients they take as a doctor, or null when they aren't one"`
	PractisingSince  *string  `json:"practising_since" nullable:"true" format:"date" doc:"Since when a doctor practises rehabilitation, or null without a licence for it. Needed to stand in for a department head. Their practising registration decides it, once there is one"`
	LicenseExpiresOn *string  `json:"license_expires_on" nullable:"true" format:"date" doc:"The licence's last day, or null when it has none. Their practising registration decides it, once there is one"`
	Skills           []string `json:"skills" uniqueItems:"true" enum:"physical,occupational,speech" doc:"What they do as a therapist"`
}

type ClinicRoleInput struct {
	AccountID
	Body ClinicRole
}

func isEqual[T comparable](a, b *T) bool { return a == b || a != nil && b != nil && *a == *b }

func parseDay(text *string) *time.Time {
	if text == nil {
		return nil
	}
	day := care.ParseDay(*text)
	return &day
}

func setLicence(update *ent.DoctorUpdate, since, expires *time.Time) *ent.DoctorUpdate {
	update.SetNillablePractisingSince(since).SetNillableLicenseExpiresOn(expires)
	if since == nil {
		update.ClearPractisingSince()
	}
	if expires == nil {
		update.ClearLicenseExpiresOn()
	}
	return update
}

func clinicRoleOf(ctx context.Context, db *ent.Client, accountID int64) (ClinicRole, error) {
	role := ClinicRole{Skills: []string{}}
	who, err := db.Doctor.Query().Where(doctor.AccountIDEQ(accountID)).Only(ctx)
	if err == nil {
		role.MaxPatients = &who.MaxPatients
		role.PractisingSince, role.LicenseExpiresOn = care.Day(who.PractisingSince), care.Day(who.LicenseExpiresOn)
	} else if !ent.IsNotFound(err) {
		return role, err
	}
	rows, err := db.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(accountID)).Order(ent.Asc(therapistskill.FieldSkill)).All(ctx)
	for _, row := range rows {
		role.Skills = append(role.Skills, string(row.Skill))
	}
	return role, err
}

func (f *Feature) showClinicRole(ctx context.Context, acc *ent.Account, in *AccountID) (*rest.Body[ClinicRole], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	role, err := clinicRoleOf(ctx, f.DB, in.Account)
	if err != nil {
		return nil, err
	}
	return rest.OK(role)
}

// setClinicRole keeps somebody in a role while they still treat patients in it.
func (f *Feature) setClinicRole(ctx context.Context, acc *ent.Account, in *ClinicRoleInput) (*rest.Body[ClinicRole], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	wanted := in.Body
	if wanted.MaxPatients == nil && (wanted.PractisingSince != nil || wanted.LicenseExpiresOn != nil) {
		return nil, rest.Invalid("max_patients", "Chỉ ghi thông tin hành nghề cho bác sĩ.")
	}
	wanted.Skills = slices.Sorted(slices.Values(wanted.Skills))
	err := f.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.Account.Query().Where(account.IDEQ(in.Account)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		now, err := clinicRoleOf(ctx, db, in.Account)
		if err != nil {
			return err
		}
		registration, err := newestRegistration(ctx, db, in.Account)
		if err != nil {
			return err
		}
		// Once there is a registration, a doctor's licence is only changed there.
		if registration != nil && wanted.MaxPatients != nil {
			wanted.PractisingSince, wanted.LicenseExpiresOn = care.Day(registration.PractisingSince), care.Day(registration.LicenseExpiresOn)
		}
		isSame := slices.Equal(now.Skills, wanted.Skills) && isEqual(now.MaxPatients, wanted.MaxPatients) &&
			isEqual(now.PractisingSince, wanted.PractisingSince) && isEqual(now.LicenseExpiresOn, wanted.LicenseExpiresOn)
		if isSame {
			return nil
		}
		treating, err := db.Assignment.Query().Where(assignment.EndedAtIsNil(),
			assignment.Or(assignment.DoctorIDEQ(in.Account), assignment.TherapistIDEQ(in.Account))).All(ctx)
		if err != nil {
			return err
		}
		for _, a := range treating {
			isKept := a.DoctorID != nil && wanted.MaxPatients != nil ||
				a.Skill != nil && slices.Contains(wanted.Skills, string(*a.Skill))
			if !isKept {
				return rest.Refuse("still_treating", "Nhân viên này vẫn đang điều trị người bệnh. Hãy bàn giao cho người khác trước.")
			}
		}
		practised, err := care.Practises(ctx, db, in.Account)
		if err != nil {
			return err
		}
		if _, err := db.TherapistSkill.Delete().Where(therapistskill.TherapistIDEQ(in.Account)).Exec(ctx); err != nil {
			return err
		}
		for _, skill := range wanted.Skills {
			if err := db.TherapistSkill.Create().SetTherapistID(in.Account).SetSkill(therapistskill.Skill(skill)).Exec(ctx); err != nil {
				return err
			}
		}
		switch {
		case wanted.MaxPatients == nil:
			_, err = db.Doctor.Delete().Where(doctor.AccountIDEQ(in.Account)).Exec(ctx)
		case now.MaxPatients == nil:
			err = db.Doctor.Create().SetAccountID(in.Account).SetMaxPatients(*wanted.MaxPatients).
				SetNillablePractisingSince(parseDay(wanted.PractisingSince)).
				SetNillableLicenseExpiresOn(parseDay(wanted.LicenseExpiresOn)).Exec(ctx)
		default:
			update := db.Doctor.Update().Where(doctor.AccountIDEQ(in.Account)).SetMaxPatients(*wanted.MaxPatients)
			err = setLicence(update, parseDay(wanted.PractisingSince), parseDay(wanted.LicenseExpiresOn)).Exec(ctx)
		}
		if err != nil {
			return err
		}
		if err := f.PractisingChanged(ctx, db, in.Account, practised); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.clinic_role_changed").On("account", in.Account).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(wanted)
}
