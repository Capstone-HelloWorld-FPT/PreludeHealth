package api_test

import (
	"encoding/json"
	"testing"

	"preludehealth/backend/internal/platform/rbac"
)

func TestBackupFilesAreMadeForWhoeverNeedsThem(t *testing.T) {
	a := newClinicApp(t)
	p := a.treat()
	head := a.person(rbac.OutagesManage)
	desk := a.person(rbac.AppointmentsManage)
	ask := func(kind string) M { return M{"kind": kind, "day": p.dayIn(0), "password": "mat-khau-dai-10"} }

	p.post(desk, "/api/downtime-packs", ask("clinical")).want(403)
	p.post(p.doctor, "/api/downtime-packs", ask("reception")).want(403)
	p.post(desk, "/api/downtime-packs", ask("reception")).want(201)
	p.post(p.doctor, "/api/downtime-packs", ask("clinical")).want(201)

	p.get(desk, "/api/downtime-packs").want(403)
	raw, err := json.Marshal(a.clinic.DB.DowntimePack.Query().AllX(t.Context()))
	if err != nil || len(raw) == 0 {
		t.Fatal(err)
	}
	p.get(head, "/api/downtime-packs").want(200).has("packs", 2)
	p.get(head, "/api/restore-check").want(200).has("locked_exercises", 0)
}
