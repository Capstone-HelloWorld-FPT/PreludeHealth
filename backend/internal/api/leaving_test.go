package api_test

import (
	"fmt"
	"testing"

	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/ent/therapistskill"
	"preludehealth/backend/internal/platform/rbac"
)

func TestSomebodyLeavesOnlyAfterTheirWorkIsHandedOver(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	admin := a.person(rbac.AccountsRolesManage)
	base := fmt.Sprintf("/api/accounts/%d", p.doctor.id)

	p.get(p.doctor, base+"/open-work").want(403)
	p.put(admin, base+"/leave/completion", nil).refused("wrong_state")
	p.put(admin, base+"/leave", M{"last_day": p.dayIn(30)}).want(200)
	p.get(admin, base+"/open-work").want(200).has("episodes", 1)
	p.put(admin, base+"/leave/completion", nil).refused("work_left")
	p.put(admin, base+"/leave/suspension", nil).want(200)

	a.clinic.DB.Assignment.Update().SetEndedAt(a.clinic.Now()).ExecX(t.Context())
	p.send("PUT", base+"/leave/completion", admin.token, nil).want(200)
	if a.db.TherapistSkill.Query().Where(therapistskill.TherapistIDEQ(p.doctor.id)).ExistX(t.Context()) {
		t.Fatal("still has a skill")
	}
	if held := a.db.Doctor.Query().Where(doctor.AccountIDEQ(p.doctor.id)).OnlyX(t.Context()).MaxPatients; held != 0 {
		t.Fatalf("still takes %d patients", held)
	}
	p.get(admin, base+"/open-work").want(200).has("episodes", 0)
	// The account itself still signs in.
	p.get(p.doctor, "/api/auth/me").want(200)
}
