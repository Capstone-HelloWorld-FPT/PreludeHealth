// Package bookings is the calendar: visits and therapy sessions, covering doctors, the waiting list for a slot, and the
// phone calls the reception still has to make. No clinical data passes here.
package bookings

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const visits, waitlist, calls = "Visits", "Waiting list", "Phone calls"
	rest.Add(grp, visits, "visits-list", http.MethodGet, "/visits", "List visits between two days", 200, f.listVisits)
	rest.Add(grp, visits, "visits-book", http.MethodPost, "/visits", "Book a visit, or plan its week", 201, f.bookVisit)
	rest.Add(grp, visits, "visits-get", http.MethodGet, "/visits/{id}", "Show a visit", 200, f.getVisit)
	rest.Add(grp, visits, "visits-move", http.MethodPatch, "/visits/{id}", "Move a visit", 200, f.moveVisit)
	rest.Add(grp, visits, "visits-cancel", http.MethodPut, "/visits/{id}/cancellation", "Cancel a visit", 200, f.cancelVisit)
	rest.Add(grp, visits, "visits-check-in", http.MethodPut, "/visits/{id}/check-in", "Record that the patient arrived", 200, f.checkIn)
	rest.Add(grp, visits, "visits-miss", http.MethodPut, "/visits/{id}/absence", "Record that the patient didn't come", 200, f.missVisit)
	rest.Add(grp, visits, "visits-cover", http.MethodPut, "/visits/{id}/covering-doctor", "Have another doctor see the patient once", 200, f.cover)
	rest.Add(grp, visits, "visits-choose", http.MethodPut, "/visits/{id}/patient-choice", "Keep the day with the covering doctor, or move", 200, f.choose)
	rest.Add(grp, visits, "therapy-sessions-list", http.MethodGet, "/therapy-sessions", "List therapy sessions between two days", 200, f.listSessions)
	rest.Add(grp, visits, "therapy-sessions-book", http.MethodPost, "/therapy-sessions", "Book a therapy session", 201, f.bookSession)
	rest.Add(grp, visits, "therapy-sessions-check-in", http.MethodPut, "/therapy-sessions/{id}/check-in", "Record that the patient arrived", 200, f.checkInSession)
	rest.Add(grp, visits, "therapy-sessions-cover", http.MethodPut, "/therapy-sessions/{id}/covering-therapist", "Have another therapist lead the session once", 200, f.coverSession)
	rest.Add(grp, visits, "therapy-sessions-miss", http.MethodPut, "/therapy-sessions/{id}/absence", "Record that the patient didn't come", 200, f.missSession)
	rest.Add(grp, visits, "therapy-sessions-move", http.MethodPatch, "/therapy-sessions/{id}", "Move a therapy session", 200, f.moveSession)
	rest.Add(grp, visits, "therapy-sessions-cancel", http.MethodPut, "/therapy-sessions/{id}/cancellation", "Cancel a therapy session", 200, f.cancelSession)
	rest.Add(grp, visits, "appointments-mine", http.MethodGet, "/me/appointments", "Show the patient's own calendar", 200, f.myAppointments)

	rest.Add(grp, waitlist, "slot-waitlist-list", http.MethodGet, "/slot-waitlist", "List who waits for a slot", 200, f.listWaiting)
	rest.Add(grp, waitlist, "slot-waitlist-join", http.MethodPost, "/slot-waitlist", "Wait for a slot", 201, f.joinWaitlist)
	rest.Add(grp, waitlist, "slot-waitlist-leave", http.MethodDelete, "/slot-waitlist/{id}", "Stop waiting for a slot", 204, f.leaveWaitlist)

	rest.Add(grp, calls, "call-tasks-list", http.MethodGet, "/call-tasks", "List the phone calls still to make", 200, f.listCalls)
	rest.Add(grp, calls, "call-tasks-finish", http.MethodPut, "/call-tasks/{id}/result", "Record how a phone call went", 200, f.finishCall)
}

var (
	mainDoctor = care.Party{Relation: care.MainDoctor, Permission: rbac.VisitsManage}
	reception  = care.Party{Relation: care.Staff, Permission: rbac.AppointmentsManage}
	decider    = care.Party{Relation: care.Decider}
)

type NewTime struct {
	ShiftID  uuid.UUID `json:"shift_id"`
	StartsAt time.Time `json:"starts_at"`
}

type MoveInput struct {
	rest.ID
	Body NewTime
}

type CancelInput struct {
	rest.ID
	Body struct {
		Reason string  `json:"reason" enum:"busy,health,transport,clinic_problem,other"`
		Note   *string `json:"note,omitempty" nullable:"true"`
	}
}

func requireOwnReason(actor care.Actor, reason string) error {
	if actor.IsPatientSide() && reason == "clinic_problem" {
		return rest.Invalid("reason", "Chỉ phòng khám mới báo cáo sự cố của phòng khám.")
	}
	return nil
}

// requireInTime: patients change their own bookings only while enough time is left. Later the reception does it.
func (f *Feature) requireInTime(ctx context.Context, db *ent.Client, actor care.Actor, startsAt time.Time) error {
	if !actor.IsPatientSide() {
		return nil
	}
	hours, err := settings.Number(ctx, db, "late_change_hours")
	if err != nil {
		return err
	}
	if f.Now().Add(time.Duration(hours) * time.Hour).After(startsAt) {
		return rest.Refuse("too_late", "Đã quá hạn để đổi lịch trên ứng dụng. Hãy gọi điện cho phòng khám.")
	}
	return nil
}

// isSoon says whether there's too little time left to count on a notice in the application. Without the clinic's number
// there always is.
func (f *Feature) isSoon(ctx context.Context, db *ent.Client, startsAt time.Time) (bool, error) {
	hours, isSet, err := settings.NumberIfSet(ctx, db, "late_change_hours")
	return !isSet || f.Now().Add(time.Duration(hours)*time.Hour).After(startsAt), err
}

// hold keeps a slot that is still ahead for the caller's transaction.
func (f *Feature) hold(ctx context.Context, db *ent.Client, to NewTime) (care.Slot, error) {
	if !to.StartsAt.After(f.Now()) {
		return care.Slot{}, rest.Invalid("starts_at", "Khung giờ này đã qua.")
	}
	return f.Shifts.Hold(ctx, db, to.ShiftID, to.StartsAt)
}
