package staffing

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/practicereport"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

// PracticeDetails is what the clinic enters. A change of any of it is a new version.
type PracticeDetails struct {
	Employment       string                 `json:"employment" enum:"permanent,collaborator"`
	LicenseNo        string                 `json:"license_no" maxLength:"50" pattern:"\\S"`
	Scope            string                 `json:"scope" maxLength:"2000" pattern:"\\S" doc:"What the licence lets them do"`
	PractisingSince  *string                `json:"practising_since" nullable:"true" format:"date" doc:"Since when they practise rehabilitation"`
	LicenseExpiresOn *string                `json:"license_expires_on" nullable:"true" format:"date" doc:"The licence's last day, or null when it has none"`
	OtherWorkplace   *string                `json:"other_workplace" nullable:"true" maxLength:"500" pattern:"\\S" doc:"Where else they practise. Needs its hours"`
	Hours            []schema.PracticeHours `json:"hours" minItems:"1" maxItems:"100"`
}

type PracticeRegistrationDTO struct {
	PracticeDetails
	VersionNo   int       `json:"version_no"`
	CompletedOn *string   `json:"completed_on" nullable:"true" format:"date" doc:"Null until the health authority has completed it"`
	CreatedAt   time.Time `json:"created_at"`
}

type PracticeRegistrationsBody struct {
	PracticeRegistrations []PracticeRegistrationDTO `json:"practice_registrations" doc:"Newest first"`
}

type PracticeRegistrationInput struct {
	AccountID
	Body PracticeDetails
}

type PracticeCompletionInput struct {
	AccountID
	Body struct {
		VersionNo   int    `json:"version_no" doc:"The version the caller saw. Refused when it isn't the newest"`
		CompletedOn string `json:"completed_on" format:"date"`
	}
}

func practiceDetailsOf(r *ent.PracticeRegistration) PracticeDetails {
	return PracticeDetails{
		Employment: string(r.Employment), LicenseNo: r.LicenseNo, Scope: r.Scope,
		PractisingSince: care.Day(r.PractisingSince), LicenseExpiresOn: care.Day(r.LicenseExpiresOn),
		OtherWorkplace: r.OtherWorkplace, Hours: r.Hours,
	}
}

func (d PracticeDetails) isSameAs(other PracticeDetails) bool {
	return d.Employment == other.Employment && d.LicenseNo == other.LicenseNo && d.Scope == other.Scope &&
		isEqual(d.PractisingSince, other.PractisingSince) && isEqual(d.LicenseExpiresOn, other.LicenseExpiresOn) &&
		isEqual(d.OtherWorkplace, other.OtherWorkplace) && slices.Equal(d.Hours, other.Hours)
}

// tidied trims the text and sorts the hours, so that the same registration always compares equal.
func (d PracticeDetails) tidied() PracticeDetails {
	d.LicenseNo, d.Scope = strings.TrimSpace(d.LicenseNo), strings.TrimSpace(d.Scope)
	if d.OtherWorkplace != nil {
		place := strings.TrimSpace(*d.OtherWorkplace)
		d.OtherWorkplace = &place
	}
	d.Hours = slices.SortedFunc(slices.Values(d.Hours), func(a, b schema.PracticeHours) int {
		return cmp.Or(cmp.Compare(a.Weekday, b.Weekday), cmp.Compare(a.StartsAt, b.StartsAt), cmp.Compare(a.EndsAt, b.EndsAt))
	})
	return d
}

var weekdays = [...]string{1: "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy", "Chủ nhật"}

// checkHours wants the hours sorted, as tidied leaves them.
func (d PracticeDetails) checkHours() error {
	isAt := func(place string) bool {
		return slices.ContainsFunc(d.Hours, func(h schema.PracticeHours) bool { return h.Place == place })
	}
	switch {
	case !isAt("clinic"):
		return rest.Invalid("hours", "Hãy ghi giờ hành nghề tại phòng khám.")
	case d.OtherWorkplace != nil && !isAt("elsewhere"):
		return rest.Invalid("hours", "Hãy ghi giờ làm ở nơi khác, để biết có trùng giờ ở phòng khám không.")
	case d.OtherWorkplace == nil && isAt("elsewhere"):
		return rest.Invalid("other_workplace", "Hãy ghi tên nơi làm khác.")
	}
	for i, h := range d.Hours {
		if h.EndsAt <= h.StartsAt {
			return rest.Invalid("hours", weekdays[h.Weekday]+": giờ kết thúc phải sau giờ bắt đầu.")
		}
		if i == 0 {
			continue
		}
		// Sorted, and the earlier ones don't overlap: only the one before can.
		if before := d.Hours[i-1]; before.Weekday == h.Weekday && h.StartsAt < before.EndsAt {
			return rest.Invalid("hours", weekdays[h.Weekday]+": giờ "+before.StartsAt+"-"+before.EndsAt+
				" trùng với "+h.StartsAt+"-"+h.EndsAt+".")
		}
	}
	return nil
}

func newestRegistration(ctx context.Context, db *ent.Client, accountID int64) (*ent.PracticeRegistration, error) {
	newest, err := db.PracticeRegistration.Query().Where(practiceregistration.AccountIDEQ(accountID)).
		Order(ent.Desc(practiceregistration.FieldVersionNo)).First(ctx)
	if ent.IsNotFound(err) {
		return nil, nil
	}
	return newest, err
}

func (f *Feature) practiceRegistrationsOf(ctx context.Context, accountID int64) (*rest.Body[PracticeRegistrationsBody], error) {
	rows, err := f.DB.PracticeRegistration.Query().Where(practiceregistration.AccountIDEQ(accountID)).
		Order(ent.Desc(practiceregistration.FieldVersionNo)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PracticeRegistrationDTO, len(rows))
	for i, r := range rows {
		out[i] = PracticeRegistrationDTO{
			PracticeDetails: practiceDetailsOf(r), VersionNo: r.VersionNo,
			CompletedOn: care.Day(r.CompletedOn), CreatedAt: r.CreatedAt,
		}
	}
	return rest.OK(PracticeRegistrationsBody{out})
}

func (f *Feature) listPracticeRegistrations(
	ctx context.Context, acc *ent.Account, in *AccountID,
) (*rest.Body[PracticeRegistrationsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	return f.practiceRegistrationsOf(ctx, in.Account)
}

// registerPractice stores a new version, or nothing when it says the same as the newest.
func (f *Feature) registerPractice(
	ctx context.Context, acc *ent.Account, in *PracticeRegistrationInput,
) (*rest.Body[PracticeRegistrationsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	wanted := in.Body.tidied()
	if err := wanted.checkHours(); err != nil {
		return nil, err
	}
	since, expires := parseDay(wanted.PractisingSince), parseDay(wanted.LicenseExpiresOn)
	if since != nil && since.After(f.Today()) {
		return nil, rest.Invalid("practising_since", "Ngày bắt đầu hành nghề không được ở tương lai.")
	}
	if since != nil && expires != nil && expires.Before(*since) {
		return nil, rest.Invalid("license_expires_on", "Ngày hết hạn phải sau ngày bắt đầu hành nghề.")
	}
	err := f.InTx(ctx, func(db *ent.Client) error {
		// Two versions saved at once wait for each other here.
		if _, err := db.Account.Query().Where(account.IDEQ(in.Account)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		role, err := clinicRoleOf(ctx, db, in.Account)
		if err != nil {
			return err
		}
		if role.MaxPatients == nil && len(role.Skills) == 0 {
			return rest.Refuse("not_a_clinician", "Chỉ bác sĩ và kỹ thuật viên có đăng ký hành nghề. Hãy chọn phần làm việc của họ trước.")
		}
		newest, err := newestRegistration(ctx, db, in.Account)
		if err != nil {
			return err
		}
		version := 1
		if newest != nil {
			if practiceDetailsOf(newest).isSameAs(wanted) {
				return nil
			}
			version = newest.VersionNo + 1
		}
		if err := db.PracticeRegistration.Create().SetAccountID(in.Account).SetVersionNo(version).
			SetEmployment(practiceregistration.Employment(wanted.Employment)).
			SetLicenseNo(wanted.LicenseNo).SetScope(wanted.Scope).
			SetNillablePractisingSince(since).SetNillableLicenseExpiresOn(expires).
			SetNillableOtherWorkplace(wanted.OtherWorkplace).SetHours(wanted.Hours).
			SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		if err := setLicence(db.Doctor.Update().Where(doctor.AccountIDEQ(in.Account)), since, expires).Exec(ctx); err != nil {
			return err
		}
		if err := f.owePracticeReport(ctx, db, in.Account, newest, wanted); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.practice_registered").On("account", in.Account).
			With(map[string]any{"version_no": version}).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return f.practiceRegistrationsOf(ctx, in.Account)
}

func (f *Feature) completePractice(
	ctx context.Context, acc *ent.Account, in *PracticeCompletionInput,
) (*rest.Body[PracticeRegistrationsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.AccountsRolesManage); err != nil {
		return nil, err
	}
	completed := care.ParseDay(in.Body.CompletedOn)
	if completed.After(f.Today()) {
		return nil, rest.Invalid("completed_on", "Ngày hoàn tất không được ở tương lai.")
	}
	err := f.InTx(ctx, func(db *ent.Client) error {
		if _, err := db.Account.Query().Where(account.IDEQ(in.Account)).ForUpdate().Only(ctx); err != nil {
			return err
		}
		newest, err := newestRegistration(ctx, db, in.Account)
		if err != nil {
			return err
		}
		if newest == nil || newest.VersionNo != in.Body.VersionNo {
			return rest.Refuse("registration_changed", "Đăng ký hành nghề vừa thay đổi. Hãy xem lại bản mới nhất.")
		}
		if newest.CompletedOn != nil && newest.CompletedOn.Equal(completed) {
			return nil
		}
		if err := newest.Update().SetCompletedOn(completed).Exec(ctx); err != nil {
			return err
		}
		// The authority can't complete what it was never told.
		if err := db.PracticeReport.Update().Where(practicereport.AccountIDEQ(in.Account), practicereport.ReportedOnIsNil(),
			practicereport.KindNEQ(practicereport.KindLeft)).SetReportedOn(completed).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "account.practice_completed").On("account", in.Account).
			With(map[string]any{"version_no": newest.VersionNo}).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return f.practiceRegistrationsOf(ctx, in.Account)
}
