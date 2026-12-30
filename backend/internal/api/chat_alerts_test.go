package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/alert"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func (a *app) emergency(who person, body M) response {
	a.Helper()
	if body["client_key"] == nil {
		body["client_key"] = uuid.NewString()
	}
	if body["symptoms"] == nil {
		body["symptoms"] = []string{"face_droop"}
	}
	return a.post(who, "/api/chat/emergency-signs", body)
}

func TestStaffWhoTellTheAssistantAboutAnEmergencyRaiseNoAlert(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	for _, staff := range []person{patient.doctor, a.person(therapistMay...), a.person(deskMay...)} {
		notices := a.db.Notification.Query().CountX(ctx)
		a.emergency(staff, M{}).want(200).is("guidance", "call_113").is("alert", "not_needed")
		a.emergency(staff, M{"patient_id": patient.patient.ID, "as": "personal"}).want(200).is("alert", "not_needed")
		a.check(a.db.Notification.Query().CountX(ctx) == notices, "somebody was told")
	}
	a.send("POST", "/api/chat/emergency-signs", "", M{}).want(401)
	a.check(a.db.Alert.Query().CountX(ctx) == 0, "an alert was raised")
}

func TestAPatientsEmergencySignLocksTheExercisesOnce(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	patient.approved(a.technique("Tập ngồi"))
	key := uuid.NewString()

	a.emergency(patient.account, M{"client_key": key}).want(200).is("alert", "sent")
	raised := a.db.Alert.Query().OnlyX(ctx)
	a.check(raised.Level == alert.LevelUrgent && raised.Source == alert.SourceChatbot, "not an urgent chatbot alert")
	a.get(patient.account, "/api/me/exercises").want(200).is("state", "alert")
	a.get(patient.doctor, "/api/alerts").want(200).is("alerts.0.source", "chatbot")
	a.check(a.hears(patient.doctor, "alert.reported") == 1, "the main doctor was not told once")

	a.emergency(patient.account, M{"client_key": key}).want(200).is("alert", "sent")
	a.check(a.hears(patient.doctor, "alert.reported") == 1, "a repeated request told the doctor again")

	a.emergency(patient.account, M{"symptoms": []string{"speech"}}).want(200).is("alert", "sent")
	merged := a.db.Alert.Query().OnlyX(ctx)
	a.check(len(merged.Symptoms) == 2, "the second report did not merge")
}

func TestARelativeReportsAnEmergencyForTheRightPatient(t *testing.T) {
	a := newApp(t)
	first, second, stranger := a.treat(), a.treat(), a.treat()
	reporter, other := a.person(), a.person()
	a.fakes.link(reporter.id, first.patient.ID)
	a.fakes.link(reporter.id, second.patient.ID)
	a.fakes.link(other.id, second.patient.ID, care.RoadmapGroup)

	a.emergency(reporter, M{}).want(200).is("alert", "choose_patient").has("patients", 2)
	a.emergency(reporter, M{"patient_id": stranger.patient.ID}).want(403)
	a.check(a.db.Alert.Query().CountX(ctx) == 0 && a.logged("access.denied") == 1, "a stranger got an alert")

	a.emergency(reporter, M{"patient_id": second.patient.ID}).want(200).is("alert", "sent")
	raised := a.db.Alert.Query().OnlyX(ctx)
	a.check(raised.EpisodeID == second.episode, "the alert is about somebody else")
	a.check(a.hears(other, "alert.emergency_reported") == 1, "the other relative was not told")
	a.check(a.hears(reporter, "alert.emergency_reported") == 0, "the reporter was told their own report")

	news := a.db.Notification.Query().AllX(ctx)
	for _, notice := range news {
		text := strings.ToLower(notice.Title + " " + notice.Body)
		for _, symptom := range []string{"face_droop", "méo miệng", "trần"} {
			a.check(!strings.Contains(text, symptom), "a notice names a symptom or the patient")
		}
	}
}

func TestAnEmergencyReachesSomebodyWithoutADoctorOrAWorkingLog(t *testing.T) {
	a := newApp(t)
	head := a.person(headMay...)
	patient := a.treat()
	a.db.Assignment.Delete().ExecX(ctx)
	a.breakLog()

	a.emergency(patient.account, M{}).want(200).is("alert", "sent")
	a.check(a.hears(head, "alert.reported") == 1, "nobody who sees every roadmap was told")
}

func TestWithoutAnOpenEpisodeThereIsNoAlert(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	a.db.TreatmentEpisode.UpdateOneID(patient.episode).SetStatus("discharged").ExecX(ctx)

	a.emergency(patient.account, M{}).want(200).is("alert", "no_episode")
}

func TestATherapistWhoIsAlsoAPatientChoosesInWhichCapacityTheyReport(t *testing.T) {
	a := newApp(t)
	patient := a.treat()
	a.allow(patient.account, rbac.TherapySessionsRecord)

	a.emergency(patient.account, M{"as": "work"}).want(200).is("alert", "not_needed")
	a.emergency(patient.account, M{}).want(200).is("alert", "not_needed")
	a.emergency(patient.account, M{"as": "personal"}).want(200).is("alert", "sent")
}
