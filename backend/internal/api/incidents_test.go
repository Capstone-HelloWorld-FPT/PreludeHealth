package api_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent/notification"
	"preludehealth/backend/internal/features/incidents"
	"preludehealth/backend/internal/platform/rbac"
)

func incident(level, assessment string) M {
	return M{
		"client_key": uuid.NewString(), "occurred_at": time.Now().Add(-time.Hour), "place": "Phòng tập 1",
		"description": "Trượt chân khi đứng dậy", "assessment": assessment, "level": level,
		"affected_condition": "Tỉnh táo", "first_aid": "Cho ngồi nghỉ", "is_patient_told": true, "is_family_told": false,
	}
}

func (a *app) toldOfIncidents(who person, kind string) int {
	a.Helper()
	return a.db.Notification.Query().Where(notification.AccountIDEQ(who.id), notification.TypeEQ(kind)).CountX(ctx)
}

func TestOnlyTheReporterAndTheHeadSeeAnIncident(t *testing.T) {
	a := newApp(t)
	reporter, other := a.person(rbac.IncidentsReport), a.person(rbac.IncidentsReport)
	head, outsider := a.person(rbac.IncidentsHandle), a.person()

	a.post(outsider, "/api/incidents", incident("NC1", "mild")).want(403)
	body := incident("NC1", "mild")
	id := a.post(reporter, "/api/incidents", body).want(201).get("incident.id").(string)
	if again := a.post(reporter, "/api/incidents", body).want(201).get("incident.id"); again != id {
		t.Fatalf("the same key made a second report: %v", again)
	}

	a.get(reporter, "/api/incidents/"+id).want(200)
	a.get(head, "/api/incidents/"+id).want(200)
	a.get(other, "/api/incidents/"+id).want(403)
	a.get(outsider, "/api/incidents/"+id).want(403)
	if seen := a.get(other, "/api/incidents").want(200).get("incidents").([]any); len(seen) != 0 {
		t.Fatalf("another reporter sees %v", seen)
	}
	if seen := a.get(head, "/api/incidents").want(200).get("incidents").([]any); len(seen) != 1 {
		t.Fatalf("the head sees %v", seen)
	}
}

func TestTheHeadIsToldOfSeriousIncidentsAtOnce(t *testing.T) {
	a := newApp(t)
	reporter, head := a.person(rbac.IncidentsReport), a.person(rbac.IncidentsHandle)
	for _, it := range []struct {
		level, assessment string
		told              int
	}{{"NC0", "mild", 0}, {"NC1", "moderate", 0}, {"NC2", "mild", 1}, {"NC3", "mild", 2}, {"NC1", "severe", 3}} {
		a.post(reporter, "/api/incidents", incident(it.level, it.assessment)).want(201)
		if told := a.toldOfIncidents(head, "incident.serious"); told != it.told {
			t.Fatalf("after %s/%s the head was told %d times, want %d", it.level, it.assessment, told, it.told)
		}
	}
}

func TestTheHeadIsRemindedToRecordPrevention(t *testing.T) {
	a := newApp(t)
	reporter, head := a.person(rbac.IncidentsReport), a.person(rbac.IncidentsHandle)
	slow := a.post(reporter, "/api/incidents", incident("NC1", "mild")).want(201).get("incident.id").(string)
	done := a.post(reporter, "/api/incidents", incident("NC0", "mild")).want(201).get("incident.id").(string)

	a.send("PATCH", "/api/incidents/"+done, reporter.token, M{"prevention": "Lát sàn chống trượt"}).want(403)
	a.send("PATCH", "/api/incidents/"+done, head.token, M{}).want(422)
	reviewed := a.send("PATCH", "/api/incidents/"+done, head.token, M{"level": "NC1", "prevention": "Lát sàn chống trượt"}).want(200)
	if reviewed.get("incident.prevention_recorded_at") == nil || reviewed.get("incident.level") != "NC1" {
		t.Fatalf("not recorded: %s", reviewed.Body)
	}

	remind := func(days, want int) {
		a.ahead = time.Duration(days) * 24 * time.Hour
		feature := &incidents.Feature{Clinic: a.clinic}
		a.noError(feature.Remind(ctx))
		a.noError(feature.Remind(ctx))
		if told := a.toldOfIncidents(head, "incident.prevention_due"); told != want {
			t.Fatalf("day %d: reminded %d times, want %d", days, told, want)
		}
	}
	remind(29, 0)
	remind(30, 1)
	remind(60, 2)
	remind(90, 2)
	a.get(head, "/api/incidents/"+slow).want(200)
}
