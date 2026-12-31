package api_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/visit"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

var registrarMay = append([]rbac.Permission{rbac.PatientsView, rbac.PatientsCreate, rbac.PatientsUpdate}, deskMay...)

func newPatient(change M) M {
	body := M{
		"client_key": uuid.New(), "first_name": "Bình", "last_name": "Lê", "date_of_birth": "1960-01-31",
		"biological_sex": "male", "phone": "0900 000 001", "uses_app": false,
	}
	for key, value := range change {
		body[key] = value
	}
	return body
}

func TestTheReceptionRegistersAPatient(t *testing.T) {
	a := newApp(t)
	desk, owner := a.person(registrarMay...), a.person()
	email := a.db.Account.GetX(ctx, owner.id).Email

	a.post(a.person(deskMay...), "/api/patients", newPatient(nil)).want(403)
	for _, wrong := range []M{
		{"first_name": "  "}, {"phone": "call me"}, {"date_of_birth": a.clinic.Today().AddDate(0, 0, 2).Format(time.DateOnly)},
		{"contact_name": "Lê Chi", "uses_app": true},
		{"account_email": email},
	} {
		a.post(desk, "/api/patients", newPatient(wrong)).want(422)
	}

	body := newPatient(nil)
	id := a.post(desk, "/api/patients", body).want(201).is("patient.phone", "0900000001").is("patient.uses_app", false).id("patient.id")
	a.post(desk, "/api/patients", body).want(201).is("patient.id", id)
	a.post(desk, "/api/patients", newPatient(nil)).refused("patient_exists")
	a.check(a.logged("patient.registered") == 1, "registering wasn't logged once")

	a.post(desk, "/api/patients", newPatient(M{"middle_name": "Thị"})).want(201)

	path := "/api/patients/" + id.String()
	delete(body, "client_key")
	body["uses_app"], body["account_email"] = true, email
	a.put(desk, path, body).want(200).is("patient.has_account", true).is("patient.uses_app", true)
	a.check(a.logged("patient.updated") == 1, "the change wasn't logged once")
	a.post(desk, "/api/patients", newPatient(M{"phone": "0900000002", "uses_app": true, "account_email": email})).want(422)
	body["account_email"] = a.db.Account.GetX(ctx, a.person().id).Email
	a.send("PUT", path, desk.token, body).refused("wrong_state")
}

func TestPatientsAreFoundByNameAndPhone(t *testing.T) {
	p := newApp(t).treat()
	desk := p.person(registrarMay...)
	p.post(desk, "/api/patients", newPatient(M{"middle_name": "Thị"})).want(201)
	p.get(desk, "/api/patients").want(200).has("patients", 2).is("patients.0.first_name", "Bình")
	p.get(desk, "/api/patients?q=th%E1%BB%8B+b%C3%ACnh").want(200).has("patients", 1)
	p.get(desk, "/api/patients?q=0001").want(200).has("patients", 1)
	p.get(desk, "/api/patients?q=%25").want(200).has("patients", 0)

	// Those who treat somebody find only their own patients.
	p.get(p.doctor, "/api/patients").want(200).has("patients", 1).is("patients.0.episodes.0.doctor.id", p.doctor.id)
	p.get(p.app.doctor(), "/api/patients").want(200).has("patients", 0)
	p.get(p.person(), "/api/patients").want(403)
	own := "/api/patients/" + p.patient.ID.String()
	p.get(p.doctor, own).want(200)
	p.get(p.app.doctor(), own).want(403)
	p.check(p.logged("record.viewed") == 0, "the main doctor's view was logged")
	p.get(desk, own).want(200)
	p.check(p.logged("record.viewed") == 1, "the reception's view wasn't logged")
}

func TestTreatmentStartsWithADoctorWhoHasRoom(t *testing.T) {
	a := newApp(t)
	desk, doctor := a.person(registrarMay...), a.doctor()
	a.db.Doctor.Update().SetMaxPatients(1).ExecX(ctx)
	start := func(phone string, who person) response {
		id := a.post(desk, "/api/patients", newPatient(M{"phone": phone})).want(201).get("patient.id").(string)
		return a.post(desk, "/api/patients/"+id+"/episodes", M{"client_key": uuid.New(), "doctor_id": who.id, "condition_code": "I63"})
	}
	start("0900000001", desk).want(422)
	opened := start("0900000002", doctor).want(201).is("patient.episodes.0.doctor.id", doctor.id)
	a.check(a.hears(doctor, "episode.opened") == 1, "the doctor wasn't told")
	start("0900000003", doctor).refused("doctor_full")

	path := "/api/patients/" + opened.get("patient.id").(string) + "/episodes"
	a.post(desk, path, M{"client_key": uuid.New(), "doctor_id": a.doctor().id, "condition_code": "I61"}).refused("episode_open")
	a.post(a.person(rbac.PatientsView), path, M{"client_key": uuid.New(), "doctor_id": doctor.id, "condition_code": "I64"}).want(403)

	a.openSlotAt(doctor, a.clinic.Now().Add(-time.Minute))
	a.get(desk, "/api/doctors").want(200).is("doctors.0.patients", 1).is("doctors.0.is_working", true).is("doctors.1.is_working", false)
}

func TestAShiftIsCutIntoSlots(t *testing.T) {
	a := newApp(t)
	head, desk, doctor, therapist := a.person(rbac.ClinicShiftsManage), a.person(registrarMay...), a.doctor(), a.therapist("physical")
	day := a.clinic.Today().AddDate(0, 0, 3)
	from := care.StartOf(day).Add(8 * time.Hour)
	shift := func(who person, start time.Time, length time.Duration) M {
		return M{"client_key": uuid.New(), "staff_id": who.id, "starts_at": start, "ends_at": start.Add(length)}
	}
	a.post(head, "/api/shifts", shift(doctor, from, 2*time.Hour)).refused("setting_missing")
	a.set("slot_minutes", "30")
	a.set("slot_capacity", "1")
	a.post(desk, "/api/shifts", shift(doctor, from, 2*time.Hour)).want(403)
	a.post(head, "/api/shifts", shift(desk, from, 2*time.Hour)).want(422)
	a.post(head, "/api/shifts", shift(doctor, from, 10*time.Minute)).want(422)
	a.post(head, "/api/shifts", shift(doctor, from, 20*time.Hour)).want(422)
	a.post(head, "/api/shifts", shift(doctor, from.AddDate(0, 0, -9), time.Hour)).want(422)

	// The last ten minutes are too short for a slot.
	id := a.post(head, "/api/shifts", shift(doctor, from, 100*time.Minute)).want(201).id("shift.id")
	a.post(head, "/api/shifts", shift(doctor, from.Add(time.Hour), time.Hour)).refused("shift_overlaps")
	other := a.post(head, "/api/shifts", shift(therapist, from, time.Hour)).want(201).id("shift.id")

	date := day.Format(time.DateOnly)
	free := "/api/free-slots?date=" + date
	a.get(desk, free).want(200).has("slots", 0)
	a.put(head, "/api/shifts/confirmations", M{"shift_ids": []uuid.UUID{id, other}}).want(200).has("confirmed", 2).has("refused", 0)
	a.get(desk, free).want(200).has("slots", 3).is("slots.0.staff.id", doctor.id)
	a.get(desk, fmt.Sprintf("%s&staff_id=%d", free, therapist.id)).want(200).has("slots", 2)

	patient := a.post(desk, "/api/patients", newPatient(nil)).want(201).get("patient.id")
	book := func(shiftID uuid.UUID, at time.Time) response {
		return a.post(desk, "/api/visits", M{"client_key": uuid.New(), "patient_id": patient, "kind": "first", "shift_id": shiftID, "starts_at": at})
	}
	book(other, from).want(422)
	book(id, from.Add(10*time.Minute)).refused("slot_full")
	visitID := book(id, from).want(201).id("visit.id")
	book(id, from).refused("slot_full")
	a.get(desk, free).want(200).has("slots", 2)
	a.get(desk, "/api/shifts?from="+date+"&to="+date).want(200).has("shifts", 2).has("staff", 2).is("shifts.0.booked", 1)

	path := "/api/shifts/" + id.String()
	a.delete(head, path).refused("shift_booked")
	a.db.Visit.UpdateOneID(visitID).SetStatus(visit.StatusCancelled).ExecX(ctx)
	a.delete(desk, path).want(403)
	a.delete(head, path).want(204)
	a.delete(head, path).want(204)
	a.check(a.logged("shift.cancelled") == 1, "cancelling wasn't logged once")
	book(id, from).refused("shift_not_confirmed")
}

func TestWhoDecidesForAPatient(t *testing.T) {
	p := newApp(t).treat()
	decides := func(want care.DecisionMakerKind) {
		t.Helper()
		maker, err := patients.DecisionMakers{}.For(ctx, p.db, p.patient.ID)
		p.noError(err)
		p.check(maker.Kind == want, "decides: "+string(maker.Kind))
	}
	decides(care.TemporarySignerDecides)
	named := p.db.Representative.Create().SetPatientID(p.patient.ID).SetFullName("Trần Bình").SaveX(ctx)
	decides(care.RepresentativeDecides)
	named.Update().SetEndedAt(p.clinic.Now()).ExecX(ctx)
	p.patient.Update().ClearContactName().ExecX(ctx)
	decides(care.PatientDecides)
}
