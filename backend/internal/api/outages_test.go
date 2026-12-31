package api_test

import (
	"fmt"
	"testing"
	"time"

	"preludehealth/backend/internal/platform/rbac"
)

func TestPaperIsTypedInAfterwards(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	head := a.person(rbac.OutagesManage)
	stranger := a.person(rbac.PatientsRecordsView)
	now := a.clinic.Now()
	at := func(hoursAgo int) string { return now.Add(-time.Duration(hoursAgo) * time.Hour).Format(time.RFC3339) }

	p.post(stranger, "/api/outages", M{"kind": "power", "started_at": at(1)}).want(403)
	outage := p.post(head, "/api/outages", M{"kind": "power", "started_at": at(1)}).want(201).id("outage.id")
	base := "/api/outages/" + outage.String()
	a.clinic.DB.Assignment.Update().SetStartedAt(now.Add(-48 * time.Hour)).ExecX(t.Context())
	entry := M{"patient_id": p.patient.ID.String(), "sheet_number": 1, "kind": "examination", "occurred_at": now.Add(-time.Minute * 30),
		"content": "Khám trên giấy", "has_newer_record": true}
	// The right is judged by the time of the event.
	p.post(stranger, base+"/entries", entry).want(403)
	id := p.post(p.doctor, base+"/entries", entry).want(201).is("entry.label", "nhập bù").is("entry.is_conflict", true).id("entry.id")
	p.post(p.doctor, base+"/entries", entry).want(201)

	p.put(head, base+"/closure", M{"paper_sheets": 2}).refused("wrong_state")
	p.inTraining(everyDay(a.useExercises()["34"]))
	item := a.clinic.DB.RoadmapItem.Query().FirstX(t.Context())
	lock := M{"patient_id": p.patient.ID.String(), "sheet_number": 2, "kind": "exercise_lock", "occurred_at": now.Add(-time.Minute * 20),
		"content": "Khóa bài vì đau", "roadmap_item_id": item.ID.String()}
	p.post(p.doctor, base+"/entries", lock).want(201)
	if !a.clinic.DB.ExerciseLock.Query().ExistX(t.Context()) {
		t.Fatal("the exercise is not locked")
	}
	p.put(head, base+"/end", M{"ended_at": now.Format(time.RFC3339)}).want(200)
	p.put(head, base+"/closure", M{"paper_sheets": 3}).refused("sheets_missing")
	p.put(head, base+"/closure", M{"paper_sheets": 2}).want(200)

	// A lock on paper is applied, even though nothing else unlocks or locks.
	choice := fmt.Sprintf("/api/backfill-entries/%s/choice", id)
	p.put(head, choice, M{"kept": "paper"}).want(403)
	p.put(p.doctor, choice, M{"kept": "both"}).want(200).is("entry.kept", "both")
	p.get(head, base+"/entries").want(200).has("entries", 2)
}
