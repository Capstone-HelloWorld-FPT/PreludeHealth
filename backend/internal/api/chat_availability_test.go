package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (a *app) availability(who person, query string) response {
	a.Helper()
	return a.get(who, "/api/chat/availability"+query).want(200)
}

func (a *app) chats(who person, body M) response {
	a.Helper()
	body["messages"] = []M{said("user", "Bại não là gì?")}
	return a.post(who, "/api/chat-messages", body)
}

func TestAPatientAsksNothingUntilTheyAgreedToTheAssistant(t *testing.T) {
	a := newApp(t, withChat(fakeModels(t)))
	patient := a.treat()
	a.allow(patient.account, rbac.GuidelinesAsk)

	a.availability(patient.account, "").is("may_ask", false).is("reason", "not_agreed").
		is("patients.0.may_ask_about", false).is("patients.0.reason", "not_agreed")
	a.chats(patient.account, M{}).want(403)
	a.chats(patient.account, M{"as": "work"}).want(403)
	a.availability(patient.account, "?as=work").is("may_ask", false)

	a.fakes.Purposes = map[uuid.UUID][]care.Purpose{patient.patient.ID: {care.ChatPurpose}}
	a.availability(patient.account, "").is("may_ask", true).is("reason", nil).is("patients.0.may_ask_about", true)
	a.chats(patient.account, M{}).want(200)

	a.takeAwayPermissions(patient.account)
	a.availability(patient.account, "").is("may_ask", false).is("reason", "not_allowed")
}

func TestStaffNeedNoConsentToAsk(t *testing.T) {
	a := newApp(t, withChat(fakeModels(t)))
	for _, staff := range []person{a.doctor(rbac.GuidelinesAsk), a.person(append(therapistMay, rbac.GuidelinesAsk)...)} {
		a.availability(staff, "").is("may_ask", true).has("patients", 0)
		a.chats(staff, M{}).want(200)
	}
}

type silentConsents struct{ care.Consents }

func (silentConsents) Agrees(context.Context, *ent.Client, uuid.UUID, care.Purpose) (bool, error) {
	return false, errors.New("the consent records are unreachable")
}

func TestNoAnswerAboutConsentIsANo(t *testing.T) {
	a := newApp(t, withChat(fakeModels(t)))
	patient := a.treat()
	a.allow(patient.account, rbac.GuidelinesAsk)
	a.clinic.Ports.Consents = silentConsents{a.clinic.Ports.Consents}

	a.availability(patient.account, "").is("may_ask", false).is("reason", "not_agreed")
	a.chats(patient.account, M{}).want(403)
}

func TestARelativeAsksAboutAPatientOnlyWithConsentAndTheirShare(t *testing.T) {
	a := newApp(t, withChat(fakeModels(t)))
	first, second := a.treat(), a.treat()
	relative := a.person()
	a.fakes.link(relative.id, first.patient.ID, care.AskAIGroup, care.RoadmapGroup)
	a.fakes.link(relative.id, second.patient.ID, care.RoadmapGroup)

	a.availability(relative, "").is("may_ask", false).is("reason", "not_allowed")
	a.allow(relative, rbac.GuidelinesAsk)
	a.availability(relative, "").is("may_ask", true).has("patients", 2)
	a.chats(relative, M{}).want(200)

	about := func(patient *treated, mayAsk bool, reason any) {
		a.Helper()
		listed := a.availability(relative, "")
		at := "patients.0"
		if listed.get("patients.0.id") != patient.patient.ID.String() {
			at = "patients.1"
		}
		listed.is(at+".may_ask_about", mayAsk).is(at+".reason", reason)
	}
	both := []care.Purpose{care.ChatPurpose, care.SharingPurpose}
	a.fakes.Purposes = map[uuid.UUID][]care.Purpose{first.patient.ID: {care.ChatPurpose}, second.patient.ID: both}
	about(first, false, "not_agreed")
	about(second, false, "not_shared")
	a.fakes.Purposes[first.patient.ID] = []care.Purpose{care.SharingPurpose}
	about(first, false, "not_agreed")
	a.fakes.Purposes[first.patient.ID] = both
	about(first, true, nil)
}
