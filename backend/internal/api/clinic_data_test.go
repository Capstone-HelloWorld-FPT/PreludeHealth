package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTheClinicSaysWhoItIsAndHowToReachIt(t *testing.T) {
	a := newApp(t)
	admin := a.person(adminMay...)
	details := func(changes M) M {
		all := M{
			"name": "Phòng khám Thử", "license_no": "01/GPHĐ", "scope": "Phục hồi chức năng", "phone": "028 1234 5678",
			"duty_phone": "0900.000.001", "nearby_hospitals": []M{{"name": "Bệnh viện Thử", "phone": "028-1111-2222"}},
		}
		for key, value := range changes {
			all[key] = value
		}
		return all
	}
	a.get(a.person(), "/api/clinic").want(200).is("clinic", nil)
	a.put(a.person(headMay...), "/api/clinic", details(nil)).want(403)
	for _, bad := range []M{
		{"license_no": " "}, {"duty_phone": "gọi lễ tân"}, {"phone": "113"}, {"nearby_hospitals": []M{{"name": "A", "phone": "x"}}},
	} {
		a.put(admin, "/api/clinic", details(bad)).want(422)
	}

	a.put(admin, "/api/clinic", details(nil)).want(200)
	a.put(admin, "/api/clinic", details(M{"scope": "Khám và phục hồi chức năng"})).want(200)
	a.get(a.person(), "/api/clinic").want(200).is("clinic.scope", "Khám và phục hồi chức năng").
		is("clinic.duty_phone", "0900000001").is("clinic.nearby_hospitals.0.phone", "02811112222")
	a.check(a.db.ClinicSetting.Query().CountX(ctx) == 2 && a.logged("clinic.changed") == 2, "each change must be one version")
}

func TestTheClinicDecidesTheLevelOfASignButNeverOfAnEmergency(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	p.inTraining(everyDay(a.useExercises()["34"]))
	level := func(symptom, level string) response {
		return a.put(head, "/api/settings/sign_level_"+symptom, M{"value": level, "reason": "Chốt"})
	}
	report := func(symptoms ...string) response {
		return a.post(p.account, p.path("/alerts"), M{"client_key": uuid.New(), "symptoms": symptoms}).want(201)
	}
	emergencies := strings.Fields("face_droop weakness speech chest_or_breath faint_or_seizure choking fracture confusion")
	for _, symptom := range emergencies {
		level(symptom, "note").want(404)
	}
	level("other", "note").want(422)
	level("fatigue", "note").want(200)

	// Only recorded: nobody is told and the exercises go on, but whoever treats the patient sees it.
	report("fatigue").is("alert.level", "note")
	a.check(a.hears(p.doctor, "alert.reported") == 0, "a note told the doctor")
	a.get(p.account, "/api/me/exercises").want(200).is("state", "active")
	a.get(p.doctor, "/api/alerts").want(200).has("alerts", 0)
	a.get(p.doctor, p.path("/alerts")).want(200).has("alerts", 1).is("alerts.0.symptoms.0", "fatigue")
	a.get(a.doctor(), p.path("/alerts")).want(403)

	open := report("fatigue", "dizziness").is("alert.level", "attention").id("alert.id")
	a.get(p.account, "/api/me/exercises").want(200).is("state", "alert")
	level("dizziness", "note").want(200)
	report("fatigue").is("alert.id", open).is("alert.level", "attention")
	level("fall", "urgent").want(200)
	report("fall").is("alert.id", open).is("alert.level", "urgent")
	closure := M{"outcome": "Ổn", "is_false_alarm": true}
	a.put(p.doctor, "/api/alerts/"+open.String()+"/closure", closure).want(200)

	for _, symptom := range emergencies {
		alert := report(symptom, "fatigue").is("alert.level", "urgent").id("alert.id")
		a.put(p.doctor, "/api/alerts/"+alert.String()+"/closure", closure).want(200)
	}
}

func TestAnExerciseNobodyApprovedIsRefusedInADraft(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})).want(201)
	// The catalogue starts without any approval.
	never := a.db.Technique.Query().FirstX(ctx)
	a.check(!never.IsActive, "an exercise was approved by itself")
	draft := p.newDraft(M{"technique_id": never.ID, "dose": "5 phút", "is_home": false})
	p.post(p.doctor, p.path("/roadmap-drafts"), draft).want(422)

	of := a.useExercises()
	p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(M{"technique_id": of["34"], "dose": "5 phút", "is_home": false})).want(201)
}
