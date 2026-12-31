package shifts

import (
	"context"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/practiceregistration"
	"preludehealth/backend/ent/schema"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type fit struct {
	minutes, places int
	isCollaborator  bool
}

// fit checks that this person may work then, whether the shift is new, moved or about to be confirmed, and says how to
// cut it into slots. itself is the shift that may overlap. It locks the person's account until the transaction ends.
func (f *Feature) fit(ctx context.Context, db *ent.Client, staffID int64, from, to time.Time, itself uuid.UUID) (fit, error) {
	var out fit
	if !to.After(f.Now()) {
		return out, rest.Invalid("ends_at", "Ca làm việc này đã qua.")
	}
	var err error
	if out.minutes, err = settings.Number(ctx, db, "slot_minutes"); err != nil {
		return out, err
	}
	if out.places, err = settings.Number(ctx, db, "slot_capacity"); err != nil {
		return out, err
	}
	if to.Before(from.Add(time.Duration(out.minutes)*time.Minute)) || !care.DateOf(from).Equal(care.DateOf(to)) {
		return out, rest.Invalid("ends_at", "Ca làm việc phải dài ít nhất một khung giờ và kết thúc trong cùng ngày.")
	}
	if err := requireOpen(ctx, db, from, to); err != nil {
		return out, err
	}

	// Two shifts of one person at the same moment wait for each other here.
	if err := lockPerson(ctx, db, staffID); err != nil {
		return out, err
	}
	practises, err := care.Practises(ctx, db, staffID)
	if err != nil {
		return out, err
	}
	if !practises {
		return out, rest.Invalid("staff_id", "Hãy chọn bác sĩ hoặc kỹ thuật viên của phòng khám.")
	}
	day := care.DateOf(from)
	if err := care.RequireRegistration(ctx, db, staffID, day); err != nil {
		return out, err
	}
	practices, err := care.PracticesInForce(ctx, db, staffID)
	if err != nil {
		return out, err
	}
	if !covers(registeredOn(day, practices[staffID]), from, to) {
		return out, rest.Refuse("outside_registered_hours",
			"Ca làm việc nằm ngoài giờ nhân viên này đã đăng ký hành nghề tại phòng khám.")
	}
	if out.isCollaborator = isCollaborator(practices[staffID]); out.isCollaborator {
		free, err := freeTime(ctx, db, staffID, from, to)
		if err != nil {
			return out, err
		}
		if !covers(free, from, to) {
			return out, rest.Refuse("outside_availability", "Ca làm việc nằm ngoài giờ rảnh mà người cộng tác đã gửi.")
		}
	}
	overlaps, err := db.Shift.Query().Where(
		shift.AccountIDEQ(staffID), shift.IDNEQ(itself), shift.CancelledAtIsNil(), shift.StartsAtLT(to), shift.EndsAtGT(from),
	).Exist(ctx)
	if err == nil && overlaps {
		err = rest.Refuse("shift_overlaps", "Nhân viên này đã có ca làm việc trùng khung giờ đó.")
	}
	return out, err
}

// lockPerson lets a booking that names this person be saved meanwhile, or the two could wait for each other forever.
func lockPerson(ctx context.Context, db *ent.Client, accountID int64) error {
	_, err := db.Account.Query().Where(account.IDEQ(accountID)).ForUpdate(sql.WithLockClause("FOR NO KEY UPDATE")).Only(ctx)
	if ent.IsNotFound(err) {
		return nil
	}
	return err
}

// covers says whether the spans together leave no gap between from and to.
func covers(spans []span, from, to time.Time) bool {
	slices.SortFunc(spans, func(a, b span) int { return a.from.Compare(b.from) })
	for _, s := range spans {
		if !s.from.After(from) && s.to.After(from) {
			from = s.to
		}
	}
	return !from.Before(to)
}

func isCollaborator(practice *ent.PracticeRegistration) bool {
	return practice != nil && practice.Employment == practiceregistration.EmploymentCollaborator
}

// clinicHours are the registered hours at the clinic, not those elsewhere.
func clinicHours(practice *ent.PracticeRegistration) []schema.PracticeHours {
	hours := []schema.PracticeHours{}
	if practice != nil {
		for _, h := range practice.Hours {
			if h.Place == "clinic" {
				hours = append(hours, h)
			}
		}
	}
	return hours
}

func registeredOn(day time.Time, practice *ent.PracticeRegistration) []span {
	weekday := (int(day.Weekday())+6)%7 + 1
	at := func(clock string) time.Time {
		// The API only stores hours in this form.
		parsed, _ := time.Parse("15:04", clock)
		return care.StartOf(day).Add(time.Duration(parsed.Hour())*time.Hour + time.Duration(parsed.Minute())*time.Minute)
	}
	var out []span
	for _, h := range clinicHours(practice) {
		if h.Weekday == weekday {
			out = append(out, span{at(h.StartsAt), at(h.EndsAt)})
		}
	}
	return out
}

func (f *Feature) askCollaborator(ctx context.Context, db *ent.Client, accountID int64) error {
	return f.Tell(ctx, db, care.Notice{
		Type: "shift.to_confirm", Title: "Có ca làm việc chờ bạn xác nhận",
		Body: "Phòng khám vừa xếp ca cho bạn. Mở mục Ca làm việc để xác nhận không trùng giờ ở nơi khác.",
	}, accountID)
}
