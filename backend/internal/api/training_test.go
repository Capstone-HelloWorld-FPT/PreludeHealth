package api_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/technique"
	"preludehealth/backend/ent/therapysession"
	"preludehealth/backend/internal/features/exercises"
	"preludehealth/backend/internal/features/uploads"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

// newClinicApp uses the real rules, alerts and files instead of the fakes.
func newClinicApp(t *testing.T) *app {
	t.Helper()
	a := newApp(t)
	a.clinic.ExerciseFits, a.clinic.Files = exercises.Fits{}, uploads.Files{}
	return a
}

// useExercises approves six exercises of the catalogue, and more if asked, and answers their IDs by code.
func (a *app) useExercises(more ...string) map[string]uuid.UUID {
	a.Helper()
	head := a.person(headMay...)
	ids := map[string]uuid.UUID{}
	codes := append([]string{"32", "34", "35", "36", "37", "42"}, more...)
	for _, t := range a.db.Technique.Query().Where(technique.CodeIn(codes...)).AllX(ctx) {
		approval := M{"approved": true, "rules_version": exercises.RulesVersion(t.Code)}
		a.put(head, "/api/exercises/"+t.ID.String()+"/review", approval).want(200).is("exercise.is_active", true)
		ids[t.Code] = t.ID
	}
	return ids
}

func answers(changes M) []M {
	all := M{}
	for _, factor := range []string{
		"can_sit", "keeps_sitting_balance", "keeps_balance", "can_stand", "follows_commands", "cooperates",
		"arms_bear_weight", "extends_wrist_and_fingers", "controls_movement", "holds_posture",
	} {
		all[factor] = "yes"
	}
	for _, factor := range []string{
		"cognitive_impairment", "headache_or_dizziness", "acute_illness_phase", "orthostatic_hypotension",
		"acute_myocardial_infarction", "unstable_angina", "heart_failure", "hypertensive_crisis", "unstable_heart_disease",
		"shock", "bleeding_risk", "acute_respiratory_failure", "severe_internal_disease", "spinal_deformity",
		"spinal_instability", "disc_herniation", "severe_osteoporosis", "pseudohypertrophic_atrophy",
		"nasopharyngeal_cancer", "electrode_allergy",
		"unhealed_fracture", "recent_injury", "unhealed_injury", "joint_dislocation", "joint_inflammation", "open_wound",
		"pressure_ulcer", "recent_surgery", "movement_may_harm", "bony_joint_block", "acute_movement_pain", "hematoma",
		"edema", "protective_contracture",
	} {
		all[factor] = "no"
	}
	out := []M{}
	for factor, answer := range all {
		if changed, ok := changes[factor]; ok {
			answer = changed
		}
		out = append(out, M{"factor_code": factor, "answer": answer})
	}

	for _, limb := range []string{"left_arm", "right_arm", "left_leg", "right_leg"} {
		isLeg := strings.HasSuffix(limb, "leg")
		spasticity := "no"
		if isLeg {
			spasticity = "yes"
		}
		out = append(out,
			M{"factor_code": "muscle_strength", "answer": "graded", "body_region": limb, "grade": 5},
			M{"factor_code": "spasticity", "answer": spasticity, "body_region": limb},
			M{"factor_code": "reduced_sensation", "answer": "no", "body_region": limb})
		if !isLeg {
			out = append(out, M{"factor_code": "arm_bears_weight", "answer": "yes", "body_region": limb})
		}
	}
	return out
}

// everyDay is an exercise that may also be done at home twice a day.
func everyDay(technique uuid.UUID) M {
	return M{
		"technique_id": technique, "dose": "3 x 10", "is_home": true, "home_days": []int{1, 2, 3, 4, 5, 6, 7},
		"home_times_per_day": 2, "home_support": "Con gái", "home_stop_when": "Chóng mặt",
	}
}

func (t *treated) newDraft(items ...M) M { return M{"client_key": uuid.New(), "items": items} }

// inTraining is a patient who agreed to a roadmap of these items.
func (t *treated) inTraining(items ...M) uuid.UUID {
	t.Helper()
	t.post(t.doctor, t.path("/examinations"), t.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})).want(201)
	version := t.post(t.doctor, t.path("/roadmap-drafts"), t.newDraft(items...)).want(201).id("roadmap.id")
	t.approve(version).want(200)
	t.fakes.SigningCodes = map[uuid.UUID]string{t.patient.ID: "123456"}
	t.consent(t.doctor, version, byCode(t, "agreed")).want(201)
	return version
}

func TestAnExerciseIsUsedOnlyAfterTheClinicApprovedIt(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	list := a.get(head, "/api/exercises").want(200).has("exercises", 28).is("exercises.0.code", "33").is("exercises.0.is_active", false)
	a.get(a.person(deskMay...), "/api/exercises").want(403)
	p.get(p.doctor, p.path("/exercise-options")).want(200).has("options", 0)
	path := "/api/exercises/" + list.id("exercises.0.id").String() + "/review"
	approval := M{"approved": true, "rules_version": 1}
	a.send("PUT", path, p.doctor.token, approval).want(403)
	a.put(head, path, approval).want(200).is("exercise.reviewed_by.id", head.id)
	p.get(p.doctor, p.path("/exercise-options")).want(200).has("options", 1).is("options.0.group", "missing_data")
	a.put(head, path, M{"approved": false}).want(200).is("exercise.is_active", false)
}

func TestADoctorDraftsFromTheExercisesThatSuit(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	of := a.useExercises()
	p.post(p.doctor, p.path("/examinations"), p.examination(M{
		"findings": answers(M{"orthostatic_hypotension": "yes", "keeps_balance": "no"}), "outpatient_fitness": fitness(nil),
	})).want(201)
	p.get(p.doctor, p.path("/exercise-options")).want(200).has("options", 6).is("blocked", nil).
		is("options.0.group", "suitable").is("options.5.group", "locked")
	p.get(p.account, p.path("/exercise-options")).want(403)

	path := p.path("/roadmap-drafts")
	p.post(p.doctor, path, p.newDraft(everyDay(of["36"]))).refused("exercise_not_allowed")
	p.post(p.doctor, path, p.newDraft(everyDay(of["34"]), everyDay(of["34"]))).want(422)
	p.post(a.doctor(), path, p.newDraft(everyDay(of["34"]))).want(403)
	body := p.newDraft(M{"technique_id": of["34"], "is_home": false})
	draft := p.post(p.doctor, path, body).want(201).is("roadmap.status", "draft").has("roadmap.items", 1).id("roadmap.id")
	a.check(p.post(p.doctor, path, body).want(201).id("roadmap.id") == draft, "sending it again drafted another")
	p.post(p.doctor, path, p.newDraft(everyDay(of["35"]))).refused("draft_exists")
	p.approve(draft).refused("dose_missing")

	passage, _ := a.passage()
	item := everyDay(of["34"])
	item["passage_ids"] = []int64{passage}
	draft = p.put(p.doctor, itemsPath(draft), M{"items": []M{item, everyDay(of["35"])}}).want(200).has("roadmap.items", 2).
		is("roadmap.items.0.dose", "3 x 10").has("roadmap.items.0.citations", 1).id("roadmap.id")
	p.approve(draft).want(200)
	p.send("PUT", itemsPath(draft), p.doctor.token, M{"items": []M{item}}).want(409)

	item["dose"] = "4 x 10"
	second := p.post(p.doctor, path, p.newDraft(item, everyDay(of["35"]))).want(201).is("roadmap.version_no", 3).id("roadmap.id")
	p.get(p.doctor, "/api/roadmap-versions/"+second.String()).want(200).has("changes_from_current.changed", 1).
		has("changes_from_current.added", 0)
}

func TestATherapySessionFromBookingToItsResults(t *testing.T) {
	a := newClinicApp(t)
	p, desk := a.treat(), a.person(deskMay...)
	of := a.useExercises()
	p.inTraining(everyDay(of["34"]), everyDay(of["35"]))
	therapist := a.therapist("physical")
	a.allow(therapist, rbac.TherapySessionsRecord)
	order := p.post(p.doctor, p.path("/therapy-orders"), M{"client_key": uuid.New(), "kind": "therapy", "skill": "physical", "session_count": 1}).
		want(201).id("order.id")

	// Now, whatever the hour, so the session is today.
	slot := a.openSlot(therapist, 0)
	booking := func(slot care.Slot) M {
		return M{"client_key": uuid.New(), "order_id": order, "shift_id": slot.ShiftID, "starts_at": slot.StartsAt}
	}
	later := a.openSlot(therapist, 48*hours)
	a.post(desk, "/api/therapy-sessions", booking(later)).refused("wrong_state")
	a.put(desk, orderPath(order, "/therapist"), M{"therapist_id": therapist.id}).want(200)
	a.post(desk, "/api/therapy-sessions", booking(a.openSlot(a.therapist("physical"), 47*hours))).want(422)
	a.post(therapist, "/api/therapy-sessions", booking(later)).want(403)
	booked := a.post(desk, "/api/therapy-sessions", booking(later)).want(201).id("session.id")
	a.post(desk, "/api/therapy-sessions", booking(a.openSlot(therapist, 72*hours))).refused("all_booked")
	path := "/api/therapy-sessions/" + booked.String()
	a.send("PUT", path+"/check-in", desk.token, nil).refused("wrong_state")
	a.db.TherapySession.UpdateOneID(booked).SetShiftID(slot.ShiftID).SetStartsAt(slot.StartsAt).SetEndsAt(slot.EndsAt).ExecX(ctx)

	work := a.get(therapist, path+"/work").want(200).has("session.exercises", 2).is("session.may_record", false).
		is("session.blocked", "Phòng khám chưa đặt ngưỡng huyết áp và mạch nên chỉ mở buổi đánh giá.")
	first, second := work.id("session.exercises.0.id"), work.id("session.exercises.1.id")
	record := M{"systolic": 125, "diastolic": 80, "pulse": 75, "results": []M{
		{"item_id": first, "result": "done"}, {"item_id": second, "result": "partial", "reason": "Mệt"},
	}}
	a.send("PUT", path+"/record", therapist.token, record).refused("wrong_state")
	colleague := a.therapist("speech")
	a.allow(colleague, rbac.TherapySessionsRecord)
	p.assign(colleague, "speech")
	a.send("PUT", path+"/check-in", colleague.token, nil).want(403)
	a.put(desk, path+"/check-in", nil).want(200)
	a.get(therapist, path+"/work").is("session.may_record", true)
	a.send("PUT", path+"/record", desk.token, record).want(403)
	a.send("PUT", path+"/record", therapist.token, record).refused("setting_missing")
	for key, value := range map[string]string{
		"training_systolic_min": "90", "training_systolic_max": "120", "training_diastolic_max": "100",
		"training_pulse_min": "50", "training_pulse_max": "110",
	} {
		a.set(key, value)
	}
	a.send("PUT", path+"/record", therapist.token, record).refused("vitals_out_of_range")
	a.set("training_systolic_max", "160")
	a.send("PUT", path+"/record", therapist.token, M{"results": record["results"]}).want(422)
	a.send("PUT", path+"/record", therapist.token, M{"results": []M{{"item_id": first, "result": "not_done"}}}).want(422)
	a.put(therapist, path+"/record", record).want(200).is("session.status", "recorded").has("session.results", 2)
	a.get(therapist, p.path("/exercise-results")).want(200).has("results", 2)
	a.check(a.db.TherapySession.GetX(ctx, booked).Status == therapysession.StatusRecorded, "the session isn't recorded")
}

func TestThePatientExercisesAtHomeUntilTheyFeelUnwell(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	of := a.useExercises()
	a.get(p.account, "/api/me/exercises").want(200).is("state", "none")
	a.get(a.person(), "/api/me/exercises").want(404)
	clinicOnly := everyDay(of["35"])
	clinicOnly["is_home"] = false
	p.inTraining(everyDay(of["34"]), clinicOnly)

	mine := a.get(p.account, "/api/me/exercises").want(200).is("state", "active").has("exercises", 1).is("exercises.0.is_today", true)
	path := "/api/me/exercises/" + mine.id("exercises.0.id").String() + "/results"
	done := func() M { return M{"client_key": uuid.New(), "result": "done"} }
	body := done()
	a.post(p.account, path, body).want(201).is("exercises.0.done_today", 1)
	a.post(p.account, path, body).want(201).is("exercises.0.done_today", 1)
	a.post(p.account, path, done()).want(201).is("exercises.0.done_today", 2)
	a.post(p.account, path, done()).refused("already_done")

	report := func(symptom string) M { return M{"client_key": uuid.New(), "symptoms": []string{symptom}} }
	a.post(a.doctor(), p.path("/alerts"), report("pain")).want(403)
	alert := a.post(p.account, p.path("/alerts"), report("pain")).want(201).is("alert.level", "attention").id("alert.id")
	a.post(p.account, p.path("/alerts"), report("speech")).want(201).is("alert.level", "urgent").is("alert.id", alert).has("alert.symptoms", 2)
	a.check(a.hears(p.doctor, "alert.reported") == 2 && a.hears(head, "alert.reported") == 2, "not everybody heard")
	a.get(p.account, "/api/me/exercises").want(200).is("state", "alert").has("exercises", 0)
	a.post(p.account, path, done()).refused("alert_open")

	a.get(p.doctor, "/api/alerts").want(200).has("alerts", 1).is("alerts.0.may_close", true)
	a.get(head, "/api/alerts").want(200).has("alerts", 1).is("alerts.0.may_close", false)
	a.get(a.doctor(), "/api/alerts").want(200).has("alerts", 0)
	a.get(p.account, "/api/alerts").want(403)
	closure := "/api/alerts/" + alert.String() + "/closure"
	a.send("PUT", closure, head.token, M{"outcome": "Ổn", "is_false_alarm": true}).want(403)
	a.send("PUT", closure, p.doctor.token, M{"outcome": "Ổn", "is_false_alarm": false}).refused("not_examined")
	p.ahead += time.Minute
	p.examine(false)
	a.put(p.doctor, closure, M{"outcome": "Ổn", "is_false_alarm": false}).want(200)
	a.check(a.hears(p.account, "alert.closed") == 1, "the patient wasn't told")
	a.get(p.account, "/api/me/exercises").want(200).is("state", "active")
}

func TestAnAlertNobodyLooksAtIsEscalatedOncePerLevel(t *testing.T) {
	a := newClinicApp(t)
	p, head := a.treat(), a.person(headMay...)
	p.inTraining(everyDay(a.useExercises()["34"]))
	a.set("alert_urgent_result_minutes", "30")
	a.set("alert_caution_accept_minutes", "60")
	report := M{"client_key": uuid.New(), "symptoms": []string{"pain"}}
	a.post(p.account, p.path("/alerts"), report).want(201).is("alert.level", "attention")
	p.ahead += 61 * time.Minute
	a.noError(a.treatment().Escalate(ctx))
	a.check(a.hears(head, "alert.late") == 1, "nobody heard that it is late")
	// Now it is worse, so they hear again.
	for _, symptom := range []string{"choking", "fracture", "confusion"} {
		a.post(p.account, p.path("/alerts"), M{"client_key": uuid.New(), "symptoms": []string{symptom}}).want(201).is("alert.level", "urgent")
	}
	a.noError(a.treatment().Escalate(ctx))
	a.noError(a.treatment().Escalate(ctx))
	a.check(a.hears(head, "alert.late") == 2, "whoever sees every roadmap wasn't told once more")
}

func TestWhoeverStayedAwayIsExaminedBeforeTheyTrain(t *testing.T) {
	a := newClinicApp(t)
	p, therapist := a.treat(), a.therapist("physical")
	p.inTraining(everyDay(a.useExercises()["34"]))
	p.assign(therapist, "physical")
	a.set("reassess_after_absent_days", "14")
	for key, value := range map[string]string{
		"training_systolic_min": "90", "training_systolic_max": "160", "training_diastolic_max": "100",
		"training_pulse_min": "50", "training_pulse_max": "110",
	} {
		a.set(key, value)
	}
	order := p.order("therapy")
	first, second := p.session(order, a.openSlot(therapist, 24*hours)), p.session(order, a.openSlot(therapist, 24*20*hours))
	a.db.TherapySession.UpdateOneID(first).SetStatus(therapysession.StatusRecorded).SetRecordedAt(a.clinic.Now()).ExecX(ctx)
	work := "/api/therapy-sessions/" + second.String() + "/work"
	a.get(therapist, work).want(200).is("session.blocked", nil)
	p.ahead = 24 * 20 * hours
	a.get(therapist, work).want(200).is("session.blocked", "Người bệnh đã vắng lâu ngày. Bác sĩ chính cần khám lại trước khi tiếp tục.")
	p.examine(false)
	a.get(therapist, work).want(200).is("session.blocked", nil)
}

func TestAnAccountBecomesADoctorOrTherapist(t *testing.T) {
	a := newApp(t)
	admin, who := a.person(rbac.AccountsRolesManage), a.treat().doctor
	other := a.person()
	path := func(p person) string { return "/api/accounts/" + itoa(p.id) + "/clinic-role" }
	a.get(admin, path(other)).want(200).is("max_patients", nil).has("skills", 0)
	a.send("PUT", path(other), other.token, M{"max_patients": 5, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).want(403)
	a.put(admin, path(other), M{"max_patients": 5, "practising_since": nil, "license_expires_on": nil, "skills": []string{"speech", "physical"}}).want(200).is("max_patients", 5).is("skills.0", "physical")
	licensed := M{"max_patients": 5, "practising_since": "2015-01-31", "license_expires_on": "2040-01-31", "skills": []string{}}
	a.put(admin, path(other), licensed).want(200)
	a.get(admin, path(other)).want(200).is("practising_since", "2015-01-31").is("license_expires_on", "2040-01-31")
	licensed["license_expires_on"] = nil
	a.put(admin, path(other), licensed).want(200)
	a.get(admin, path(other)).want(200).is("practising_since", "2015-01-31").is("license_expires_on", nil)
	licensed["max_patients"] = nil
	a.send("PUT", path(other), admin.token, licensed).want(422)
	a.put(admin, path(other), M{"max_patients": nil, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).want(200)
	a.send("PUT", path(who), admin.token, M{"max_patients": nil, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).refused("still_treating")
	a.put(admin, path(who), M{"max_patients": 1, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).want(200)
	a.send("PUT", path(person{id: 999999}), admin.token, M{"max_patients": 5, "practising_since": nil, "license_expires_on": nil, "skills": []string{}}).want(404)
}

func (a *app) uploadConsent(who person, content string) response {
	return a.attach(who, "/api/treatment-consent-files", content)
}

func (a *app) attach(who person, path, content string) response {
	r := httptest.NewRequest("POST", path, strings.NewReader(content))
	r.Header.Set("Authorization", "Bearer "+who.token)
	w := httptest.NewRecorder()
	a.handler.ServeHTTP(w, r)
	return response{w, a.T}
}

func TestAPaperConsentKeepsItsSignature(t *testing.T) {
	a := newClinicApp(t)
	p, desk := a.treat(), a.person(deskMay...)
	of := a.useExercises()
	p.post(p.doctor, p.path("/examinations"), p.examination(M{"findings": answers(nil), "outpatient_fitness": fitness(nil)})).want(201)
	version := p.post(p.doctor, p.path("/roadmap-drafts"), p.newDraft(everyDay(of["34"]))).want(201).id("roadmap.id")
	p.approve(version).want(200)

	const paper = "%PDF-1.7 signed"
	a.uploadConsent(p.account, paper).want(403)
	a.uploadConsent(desk, "just words").want(422)
	a.uploadConsent(desk, "%PDF-"+strings.Repeat("x", 10<<20)).want(413)
	file := a.uploadConsent(desk, paper).want(201).id("file_id")
	signed := func() M {
		return M{"client_key": uuid.New(), "explained_by_id": p.doctor.id, "decision": "agreed", "method": "paper", "evidence_file_id": file}
	}
	p.consent(p.doctor, version, signed()).want(422)
	consent := p.consent(desk, version, signed()).want(201).id("treatment_consent.id")
	p.consent(desk, version, signed()).want(422)

	path := "/api/treatment-consents/" + consent.String() + "/file"
	shown := a.get(p.doctor, path).want(200)
	a.check(shown.Body.String() == paper && shown.Header().Get("Cache-Control") == "private, no-store", "the file isn't what was signed")
	a.get(a.doctor(), path).want(403)
	a.get(p.account, path).want(403)
}
