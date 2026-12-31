package api_test

import (
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/platform/rbac"
)

func TestNobodyFindsTheirOwnRecordInTheClinicsLists(t *testing.T) {
	p := treatWithNumbers(t)
	for _, permission := range append([]rbac.Permission{rbac.PatientsView, rbac.RoadmapsViewAll}, deskMay...) {
		p.allow(p.account, permission)
	}
	desk := p.person(append([]rbac.Permission{rbac.PatientsView, rbac.RoadmapsViewAll}, deskMay...)...)
	p.book(p.openSlot(p.doctor, 72*hours))
	p.approved(p.technique("A"))
	p.order("therapy")
	p.post(p.doctor, p.path("/alerts"), M{"client_key": uuid.New(), "symptoms": []string{"pain"}}).want(201)

	days := "?from=" + p.dayIn(0) + "&to=" + p.dayIn(10)
	for path, list := range map[string]string{
		"/api/patients": "patients", "/api/visits" + days: "visits", "/api/therapy-orders": "orders", "/api/alerts": "alerts",
	} {
		p.get(desk, path).want(200).has(list, 1)
		p.get(p.account, path).want(200).has(list, 0)
	}
}

func TestADoctorWhoLeftOrIsThePatientSeesNobody(t *testing.T) {
	p := treatWithNumbers(t)
	desk, gone := p.person(deskMay...), p.app.doctor()
	first := func(who person) M {
		body := at(p.openSlot(who, 48*hours))
		body["client_key"], body["patient_id"], body["kind"] = uuid.New(), p.patient.ID, "first"
		return body
	}
	id := p.book(p.openSlot(p.doctor, 72*hours))
	visit := p.db.Visit.GetX(ctx, id)
	p.openSlotAt(gone, *visit.StartsAt)
	body := first(gone)
	p.db.Account.UpdateOneID(gone.id).SetStatus(account.StatusSuspended).ExecX(ctx)
	p.post(desk, "/api/visits", body).refused("shift_not_confirmed")
	p.send("PUT", visitPath(id, "/covering-doctor"), desk.token, M{"doctor_id": gone.id}).want(422)
	p.db.Doctor.Create().SetAccountID(p.account.id).SetMaxPatients(5).ExecX(ctx)
	p.post(desk, "/api/visits", first(p.account)).want(422)
}
