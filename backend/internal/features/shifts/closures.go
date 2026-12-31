package shifts

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/calltask"
	"preludehealth/backend/ent/clinicclosure"
	"preludehealth/backend/ent/notification"
	"preludehealth/backend/ent/openinghours"
	"preludehealth/backend/ent/shift"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

const maxClosureDays = 31

func (f *Feature) registerCalendar(grp *huma.Group) {
	const tag = "Clinic calendar"
	rest.Add(grp, tag, "clinic-calendar-show", http.MethodGet, "/clinic-calendar", "Show the opening hours and the days off between two days", 200, f.showCalendar)
	rest.Add(grp, tag, "opening-hours-save", http.MethodPut, "/opening-hours", "Replace the weekly opening hours", 204, f.saveHours)
	rest.Add(grp, tag, "clinic-closures-add", http.MethodPost, "/clinic-closures", "Add days off, close their shifts and have the booked patients phoned", 201, f.addClosures)
	rest.Add(grp, tag, "clinic-closures-remove", http.MethodDelete, "/clinic-closures/{id}", "Remove a day off that isn't over", 204, f.removeClosure)
}

type OpeningHoursDTO struct {
	Weekday  int    `json:"weekday" minimum:"0" maximum:"6" doc:"0 is Sunday"`
	Half     string `json:"half" enum:"morning,afternoon"`
	OpensAt  string `json:"opens_at" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"From 12:00 in the afternoon"`
	ClosesAt string `json:"closes_at" pattern:"^([01][0-9]|2[0-3]):[0-5][0-9]$" doc:"By 12:00 in the morning"`
}

type ClinicClosureDTO struct {
	ID   uuid.UUID `json:"id"`
	Day  string    `json:"day" format:"date"`
	Half string    `json:"half" enum:"whole,morning,afternoon"`
	Kind string    `json:"kind" enum:"legal,clinic" doc:"Legal deadlines skip only the holidays by law"`
	Name string    `json:"name"`
}

type calendarBody struct {
	OpeningHours []OpeningHoursDTO  `json:"opening_hours" doc:"A half of a weekday that isn't listed is closed. Empty until the clinic enters them"`
	Closures     []ClinicClosureDTO `json:"closures" doc:"Earliest first"`
}

func (f *Feature) showCalendar(ctx context.Context, acc *ent.Account, in *ListInput) (*rest.Body[calendarBody], error) {
	err := f.RequirePermission(ctx, acc,
		rbac.ClinicSettingsManage, rbac.ClinicShiftsManage, rbac.AppointmentsManage, rbac.AppointmentsCoversAssign)
	if err != nil {
		return nil, err
	}
	hours, err := f.DB.OpeningHours.Query().Order(ent.Asc(openinghours.FieldWeekday, openinghours.FieldOpensAt)).All(ctx)
	if err != nil {
		return nil, err
	}
	closures, err := f.DB.ClinicClosure.Query().
		Where(clinicclosure.DayGTE(care.ParseDay(in.From)), clinicclosure.DayLTE(care.ParseDay(in.To))).
		Order(ent.Asc(clinicclosure.FieldDay, clinicclosure.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	out := calendarBody{make([]OpeningHoursDTO, len(hours)), make([]ClinicClosureDTO, len(closures))}
	for i, h := range hours {
		out.OpeningHours[i] = toHoursDTO(h)
	}
	for i, c := range closures {
		out.Closures[i] = ClinicClosureDTO{c.ID, c.Day.Format(time.DateOnly), string(c.Half), string(c.Kind), c.Name}
	}
	return rest.OK(out)
}

func toHoursDTO(h *ent.OpeningHours) OpeningHoursDTO {
	return OpeningHoursDTO{h.Weekday, string(h.Half), h.OpensAt, h.ClosesAt}
}

type HoursInput struct {
	Body struct {
		OpeningHours []OpeningHoursDTO `json:"opening_hours" minItems:"1" maxItems:"14"`
	}
}

// saveHours leaves the shifts that exist as they are: only new ones must fit the new hours.
func (f *Feature) saveHours(ctx context.Context, acc *ent.Account, in *HoursInput) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, h := range in.Body.OpeningHours {
		key := fmt.Sprint(h.Weekday, h.Half)
		switch {
		case seen[key]:
			return nil, rest.Invalid("opening_hours", "Mỗi buổi chỉ có một giờ mở cửa.")
		case h.OpensAt >= h.ClosesAt:
			return nil, rest.Invalid("opening_hours", "Giờ đóng cửa phải sau giờ mở cửa.")
		case h.Half == "morning" && h.ClosesAt > noon || h.Half == "afternoon" && h.OpensAt < noon:
			return nil, rest.Invalid("opening_hours", "Buổi sáng phải kết thúc trước hoặc đúng 12:00, buổi chiều bắt đầu từ 12:00.")
		}
		seen[key] = true
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := lockCalendar(ctx, db); err != nil {
			return err
		}
		saved, err := db.OpeningHours.Query().All(ctx)
		if err != nil {
			return err
		}
		isSame := len(saved) == len(in.Body.OpeningHours) && !slices.ContainsFunc(saved, func(h *ent.OpeningHours) bool {
			return !slices.Contains(in.Body.OpeningHours, toHoursDTO(h))
		})
		if isSame {
			return nil
		}
		if _, err := db.OpeningHours.Delete().Exec(ctx); err != nil {
			return err
		}
		err = db.OpeningHours.MapCreateBulk(in.Body.OpeningHours, func(create *ent.OpeningHoursCreate, i int) {
			h := in.Body.OpeningHours[i]
			create.SetWeekday(h.Weekday).SetHalf(openinghours.Half(h.Half)).SetOpensAt(h.OpensAt).SetClosesAt(h.ClosesAt)
		}).Exec(ctx)
		if err != nil {
			return err
		}
		return audit.By(acc.ID, "opening_hours.changed").Record(ctx, db)
	})
}

type ClinicClosuresInput struct {
	Body struct {
		From string `json:"from" format:"date"`
		To   string `json:"to" format:"date" doc:"The last day off, the same as from for one day"`
		Half string `json:"half" enum:"whole,morning,afternoon" doc:"Which part of each day"`
		Kind string `json:"kind" enum:"legal,clinic"`
		Name string `json:"name" maxLength:"200" pattern:"\\S"`
	}
}

type closuresAddedBody struct {
	ClosedShifts int `json:"closed_shifts"`
	ToRebook     int `json:"to_rebook" doc:"How many bookings the reception has to move. None is cancelled"`
}

func (f *Feature) addClosures(ctx context.Context, acc *ent.Account, in *ClinicClosuresInput) (*rest.Body[closuresAddedBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage); err != nil {
		return nil, err
	}
	from, to := care.ParseDay(in.Body.From), care.ParseDay(in.Body.To)
	half := clinicclosure.Half(in.Body.Half)
	switch {
	case from.Before(f.Today()):
		return nil, rest.Invalid("from", "Ngày nghỉ không được ở quá khứ.")
	case to.Before(from):
		return nil, rest.Invalid("to", "Ngày cuối phải từ ngày đầu trở đi.")
	case !to.Before(from.AddDate(0, 0, maxClosureDays)):
		return nil, rest.Invalid("to", fmt.Sprintf("Mỗi lần nhập nhiều nhất %d ngày.", maxClosureDays))
	}
	var out closuresAddedBody
	err := f.InTx(ctx, func(db *ent.Client) error {
		if err := lockCalendar(ctx, db); err != nil {
			return err
		}
		overlapping := db.ClinicClosure.Query().Where(clinicclosure.DayGTE(from), clinicclosure.DayLTE(to))
		if half != clinicclosure.HalfWhole {
			overlapping.Where(clinicclosure.HalfIn(clinicclosure.HalfWhole, half))
		}
		taken, err := overlapping.Order(ent.Asc(clinicclosure.FieldDay)).First(ctx)
		if err == nil {
			return rest.Invalid("from", "Ngày "+taken.Day.Format("02/01/2006")+" đã có trong lịch nghỉ.")
		}
		if !ent.IsNotFound(err) {
			return err
		}
		for day := from; !day.After(to); day = day.AddDate(0, 0, 1) {
			c, err := db.ClinicClosure.Create().SetDay(day).SetHalf(half).SetKind(clinicclosure.Kind(in.Body.Kind)).
				SetName(strings.TrimSpace(in.Body.Name)).SetCreatedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
			if err != nil {
				return err
			}
			if err := audit.By(acc.ID, "clinic_closure.added").On("clinic_closure", c.ID).Record(ctx, db); err != nil {
				return err
			}
			if err := f.closeDay(ctx, db, acc, day, half, &out); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(out)
}

// closeDay closes the shifts of that day or half, and has the reception phone every patient booked then. It cancels no
// booking and looks for nobody to stand in.
func (f *Feature) closeDay(
	ctx context.Context, db *ent.Client, acc *ent.Account, day time.Time, half clinicclosure.Half, out *closuresAddedBody,
) error {
	start, end := care.StartOf(day), care.StartOf(day.AddDate(0, 0, 1))
	switch half {
	case clinicclosure.HalfMorning:
		end = start.Add(12 * time.Hour)
	case clinicclosure.HalfAfternoon:
		start = start.Add(12 * time.Hour)
	}
	// Booking a slot locks the same rows, so nobody books one while it closes.
	// shortcut: a shift over both halves closes whole when one is off, split it once the shifts page can add such shifts.
	closing, err := db.Shift.Query().Where(
		shift.CancelledAtIsNil(), shift.StartsAtLT(end), shift.EndsAtGT(start), shift.EndsAtGT(f.Now()),
	).Order(ent.Asc(shift.FieldID)).ForUpdate().All(ctx)
	if err != nil {
		return err
	}
	ids := make([]uuid.UUID, len(closing))
	for i, s := range closing {
		ids[i] = s.ID
		if err := s.Update().SetCancelledAt(f.Now()).Exec(ctx); err != nil {
			return err
		}
		if err := audit.By(acc.ID, "shift.cancelled").On("shift", s.ID).Record(ctx, db); err != nil {
			return err
		}
	}

	visits, err := db.Visit.Query().Where(
		visit.StatusEQ(visit.StatusBooked), visit.StartsAtGT(f.Now()),
		visit.Or(visit.ShiftIDIn(ids...), visit.And(visit.StartsAtGTE(start), visit.StartsAtLT(end))),
	).All(ctx)
	if err != nil {
		return err
	}
	for _, v := range visits {
		if err := f.AskToCall(ctx, db, v.PatientID, calltask.KindRebook, care.About{VisitID: v.ID}); err != nil {
			return err
		}
	}
	sessions, err := db.TherapySession.Query().Where(
		therapysession.StatusEQ(therapysession.StatusBooked), therapysession.StartsAtGT(f.Now()),
		therapysession.Or(therapysession.ShiftIDIn(ids...), therapysession.And(therapysession.StartsAtGTE(start), therapysession.StartsAtLT(end))),
	).WithEpisode().All(ctx)
	if err != nil {
		return err
	}
	for _, s := range sessions {
		if err := f.AskToCall(ctx, db, s.Edges.Episode.PatientID, calltask.KindRebook, care.About{SessionID: s.ID}); err != nil {
			return err
		}
	}
	out.ClosedShifts += len(closing)
	out.ToRebook += len(visits) + len(sessions)
	return nil
}

func (f *Feature) removeClosure(ctx context.Context, acc *ent.Account, in *rest.ID) (*struct{}, error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage); err != nil {
		return nil, err
	}
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		if err := lockCalendar(ctx, db); err != nil {
			return err
		}
		c, err := db.ClinicClosure.Get(ctx, in.ID)
		if err != nil {
			return err
		}
		if c.Day.Before(f.Today()) {
			return rest.Refuse("wrong_state", "Ngày nghỉ này đã qua.")
		}
		if err := db.ClinicClosure.DeleteOne(c).Exec(ctx); err != nil {
			return err
		}
		return audit.By(acc.ID, "clinic_closure.removed").On("clinic_closure", c.ID).Record(ctx, db)
	})
}

const nextYearNotice = "clinic_closures.next_year"

// RemindNextYear reminds whoever manages the calendar once, while next year has no day off yet.
func (f *Feature) RemindNextYear(ctx context.Context) error {
	days, err := settings.Number(ctx, f.DB, "closure_calendar_reminder_days")
	if err != nil {
		return err
	}
	newYear := time.Date(f.Today().Year()+1, 1, 1, 0, 0, 0, 0, time.UTC)
	remindFrom := newYear.AddDate(0, 0, -days)
	if f.Today().Before(remindFrom) {
		return nil
	}
	return f.InTx(ctx, func(db *ent.Client) error {
		// Locked, so two servers don't both send the reminder.
		if err := lockCalendar(ctx, db); err != nil {
			return err
		}
		isEntered, err := db.ClinicClosure.Query().Where(clinicclosure.DayGTE(newYear)).Exist(ctx)
		if err != nil || isEntered {
			return err
		}
		isReminded, err := db.Notification.Query().
			Where(notification.TypeEQ(nextYearNotice), notification.CreatedAtGTE(care.StartOf(remindFrom))).Exist(ctx)
		if err != nil || isReminded {
			return err
		}
		return f.TellHolders(ctx, db, care.Notice{
			Type: nextYearNotice, Title: fmt.Sprintf("Hãy nhập lịch nghỉ năm %d", newYear.Year()),
			Body: "Chưa có ngày nghỉ nào của năm sau. Các hạn và ca làm việc của năm sau tính theo lịch này.",
		}, rbac.ClinicSettingsManage)
	})
}
