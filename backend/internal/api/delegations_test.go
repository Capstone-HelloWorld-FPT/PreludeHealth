package api_test

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/accesslog"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/upload"
	"preludehealth/backend/internal/features/delegations"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
)

// away is a clinic whose head can lend their role to a qualified doctor.
type away struct {
	*app
	root, head, standIn person
	role                int64
	document            uuid.UUID
}

func newAway(t *testing.T) *away {
	a := newApp(t)
	id, token := a.signUp(superAdmin)
	w := &away{app: a, root: person{id, token}, head: a.person(), standIn: a.doctor()}
	var nodes []string
	for _, permission := range append([]rbac.Permission{rbac.HeadDelegationsManage, rbac.AccountsRolesManage}, headMay...) {
		nodes = append(nodes, string(permission))
	}
	w.role = a.role(token, "head", nodes...)
	a.db.AccountRole.Create().SetAccountID(w.head.id).SetRoleID(w.role).ExecX(ctx)
	a.db.Doctor.Update().SetPractisingSince(a.clinic.Today().AddDate(-5, 0, 0)).ExecX(ctx)
	w.document = a.db.Upload.Create().SetKind(upload.KindDelegationDocument).SetContentType("application/pdf").
		SetSizeBytes(1).SetUploadedBy(w.head.id).SaveX(ctx).ID
	a.fakes.UsableFiles = []uuid.UUID{w.document}
	return w
}

func (w *away) day(days int) string {
	return w.clinic.Today().AddDate(0, 0, days).Format(time.DateOnly)
}

func (w *away) lend(by person, from, to int, more ...M) response {
	w.Helper()
	body := M{
		"from_account_id": w.head.id, "to_account_id": w.standIn.id, "role_id": w.role,
		"starts_on": w.day(from), "ends_on": w.day(to), "document_file_id": w.document,
	}
	for _, fields := range more {
		for name, value := range fields {
			body[name] = value
		}
	}
	return w.post(by, "/api/head-delegations", body)
}

func (w *away) mayActAsHead() bool {
	w.Helper()
	return w.get(w.standIn, "/api/settings").Code == 200
}

func (w *away) remind() {
	w.Helper()
	w.noError((&delegations.Feature{Clinic: w.clinic}).Remind(ctx))
}

func TestAStandInHasTheHeadsPermissionsUntilRevoked(t *testing.T) {
	w := newAway(t)
	w.check(!w.mayActAsHead(), "the doctor was the head before any delegation")
	lent := w.lend(w.head, 0, 10).want(201).is("delegation.to.id", w.standIn.id).is("delegation.ends_on", w.day(10))
	w.check(w.mayActAsHead(), "the stand-in can't act")

	holders, err := w.clinic.HolderIDs(ctx, w.db, rbac.ClosuresDecide)
	w.noError(err)
	w.check(len(holders) == 3, "the stand-in isn't told what the head is told")

	path := "/api/head-delegations/" + lent.id("delegation.id").String()
	w.delete(w.head, path).want(204)
	w.delete(w.head, path).want(204)
	w.check(!w.mayActAsHead(), "the stand-in still acts after the delegation was revoked")
	w.check(w.logged("head_delegation.created") == 1 && w.logged("head_delegation.revoked") == 1, "each change is logged once")
}

func TestADelegationStartsAndEndsByItself(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 1, 10).want(201)
	w.check(!w.mayActAsHead(), "the delegation runs before its first day")
	now := w.clinic.Now()
	w.db.HeadDelegation.Update().SetStartsAt(now.Add(-48 * hours)).ExecX(ctx)
	w.check(w.mayActAsHead(), "the delegation doesn't start by itself")
	w.db.HeadDelegation.Update().SetEndsAt(now.Add(-time.Second)).ExecX(ctx)
	w.check(!w.mayActAsHead(), "the delegation runs after its last day")
	w.remind()
	w.remind()
	w.check(w.logged("head_delegation.expired") == 1, "the end is logged once")
}

func TestAStandInCannotPassTheRoleOn(t *testing.T) {
	w := newAway(t)
	id := w.lend(w.head, 0, 10).want(201).id("delegation.id")
	w.get(w.standIn, "/api/head-delegations").want(200).has("delegations", 1)
	w.lend(w.standIn, 11, 20).want(403)
	w.delete(w.standIn, "/api/head-delegations/"+id.String()).want(403)
	w.post(w.standIn, "/api/accounts/"+itoa(w.standIn.id)+"/roles", M{"role_id": w.role}).want(403)
	w.lend(w.person(rbac.HeadDelegationsManage), 11, 20).want(403)
}

func TestTheFormOffersOnlyWhatMayBeLentAndWhoQualifies(t *testing.T) {
	w := newAway(t)
	path := "/api/head-delegations/options"
	w.get(w.standIn, path).want(403)
	other := w.doctor()
	options := w.get(w.head, path).want(200)
	options.has("doctors", 1).is("doctors.0.id", w.standIn.id).is("doctors.0.until", nil).
		is("doctors.0.from", w.clinic.Today().AddDate(-5, 0, 0).AddDate(3, 0, 0).Format(time.DateOnly))
	offered := 0
	for _, option := range options.get("roles").([]any) {
		option := option.(map[string]any)
		if option["account"].(map[string]any)["id"] == float64(w.head.id) && option["role"].(map[string]any)["id"] == float64(w.role) {
			offered++
		}
	}
	w.check(offered == 1, "the head isn't offered their own role")

	w.db.Doctor.Update().SetPractisingSince(w.clinic.Today().AddDate(-5, 0, 0)).
		SetLicenseExpiresOn(w.clinic.Today().AddDate(0, 0, -1)).ExecX(ctx)
	w.get(w.head, path).want(200).has("doctors", 0)
	w.db.Doctor.Update().ClearLicenseExpiresOn().ExecX(ctx)
	w.db.Account.UpdateOneID(other.id).SetStatus("suspended").ExecX(ctx)
	w.get(w.head, path).want(200).has("doctors", 1)

	// Who only stands in may look, and has nothing to lend.
	w.lend(w.head, 0, 10).want(201)
	for _, option := range w.get(w.standIn, path).want(200).get("roles").([]any) {
		id := option.(map[string]any)["role"].(map[string]any)["id"]
		w.check(id != float64(w.role), "a stand-in is offered the role they were lent")
	}
}

func TestTheLogSaysForWhomAStandInActed(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 10).want(201)
	w.put(w.standIn, "/api/settings/missed_sessions_limit", M{"value": 4}).want(200)
	entries := w.db.AccessLog.Query().Where(accesslog.AccountIDEQ(w.standIn.id), accesslog.ActingForIDEQ(w.head.id)).CountX(ctx)
	w.check(entries == 1, "the log doesn't name the head")
	w.get(w.root, "/api/audit-logs").want(200).is("logs.0.acting_for.id", w.head.id)

	// The head's role would allow this too, but the doctor may do it on their own.
	w.post(w.standIn, "/api/data-breaches", M{
		"client_key": uuid.New(), "detected_at": w.clinic.Now().Add(-hours), "is_attack": false, "data_kinds": "Email",
	}).want(201)
	w.check(w.db.AccessLog.Query().Where(accesslog.ActingForIDNotNil()).CountX(ctx) == 1, "their own work is logged as the head's")
}

func TestTheSignedDocumentCanBeReadLater(t *testing.T) {
	w := newAway(t)
	upload := func(who person) response {
		r := httptest.NewRequest("POST", "/api/head-delegation-files", strings.NewReader("%PDF-1.7 signed"))
		r.Header.Set("Authorization", "Bearer "+who.token)
		recorder := httptest.NewRecorder()
		w.handler.ServeHTTP(recorder, r)
		return response{recorder, w.T}
	}
	upload(w.standIn).want(403)
	file := upload(w.head).want(201).id("file_id")
	w.fakes.UsableFiles = append(w.fakes.UsableFiles, file)
	path := "/api/head-delegations/" + w.lend(w.head, 1, 10, M{"document_file_id": file}).want(201).id("delegation.id").String()
	w.check(w.get(w.head, path+"/document").want(200).Body.String() == "%PDF-1.7 signed", "another file came back")
	w.get(w.head, path+"/approval").want(404)
	w.get(w.standIn, path+"/document").want(403)
}

func TestWhoMayStandIn(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 10, M{"to_account_id": w.head.id}).want(422)
	w.lend(w.head, 0, 10, M{"to_account_id": w.person().id}).want(422)
	w.lend(w.head, 0, 10, M{"from_account_id": w.person().id}).want(422)
	w.lend(w.head, 0, 10, M{"document_file_id": uuid.New()}).want(422)
	w.lend(w.head, -5, -1).want(422)
	w.lend(w.head, 5, 4).want(422)

	w.db.Doctor.Update().SetPractisingSince(w.clinic.Today().AddDate(0, -35, 0)).ExecX(ctx)
	w.lend(w.head, 0, 10).want(422)
	w.db.Doctor.Update().SetPractisingSince(w.clinic.Today().AddDate(-5, 0, 0)).
		SetLicenseExpiresOn(w.clinic.Today().AddDate(0, 0, 9)).ExecX(ctx)
	w.lend(w.head, 0, 10).want(422)
	w.lend(w.head, 0, 9).want(201)
}

func TestOneStandInAtATimeAndApprovalFromNinetyDays(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 89).refused("approval_document_missing")
	w.lend(w.head, 0, 59).want(201)
	w.lend(w.head, 59, 70).refused("delegation_overlaps")
	// Two in a row are one absence.
	w.lend(w.head, 60, 100).refused("approval_document_missing")
	w.lend(w.head, 60, 100, M{"approval_file_id": w.document}).want(201).is("delegation.has_approval", true)
	w.lend(w.head, 102, 150).want(201)
}

func TestLongAbsencesAreRemindedOnceEach(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 13).want(201)
	w.lend(w.head, 14, 200, M{"approval_file_id": w.document}).want(201)
	const kind = "head_delegation.absence"
	for _, step := range []struct{ day, notices int }{{13, 0}, {14, 1}, {15, 1}, {95, 2}, {179, 3}, {190, 3}} {
		w.ahead = time.Duration(step.day) * 24 * hours
		w.remind()
		w.remind()
		for _, who := range []person{w.head, w.standIn, w.root} {
			if got := w.hears(who, kind); got != step.notices {
				t.Fatalf("day %d: %d notices, want %d", step.day+1, got, step.notices)
			}
		}
	}
}

func TestLosingTheRoleEndsWhatWasLent(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 10).want(201)
	held := w.db.AccountRole.Query().Where(accountrole.AccountIDEQ(w.head.id)).OnlyIDX(ctx)
	w.delete(w.root, "/api/accounts/"+itoa(w.head.id)+"/roles/"+itoa(held)).want(204)
	w.check(!w.mayActAsHead(), "the stand-in outlasts the head")
	w.check(w.logged("head_delegation.revoked") == 1, "the end isn't logged")
	w.delete(w.root, "/api/roles/"+itoa(w.role)).want(409)
}

func TestADelegationIsUndoneWhenItCannotBeLogged(t *testing.T) {
	w := newAway(t)
	w.breakLog()
	w.lend(w.head, 0, 10).want(500)
	w.check(w.db.HeadDelegation.Query().CountX(ctx) == 0, "the delegation was saved without a log entry")
}

func TestAnEntryThatWaitedStillNamesTheHead(t *testing.T) {
	w := newAway(t)
	w.lend(w.head, 0, 10).want(201)
	standIn := w.db.Account.GetX(ctx, w.standIn.id)
	request := audit.MayWait(rbac.WithActing(ctx, standIn.ID))
	w.noError(w.clinic.RequirePermission(request, standIn, rbac.ClinicClinicalSettingsManage))

	w.breakLog()
	w.noError(w.clinic.InTx(request, func(db *ent.Client) error {
		return audit.By(standIn.ID, "examination.emergency_found").Record(request, db)
	}))
	_, err := w.sql.ExecContext(ctx, "ALTER TABLE access_logs DROP CONSTRAINT log_is_down")
	w.noError(err)
	w.noError(w.clinic.WritePendingLog(ctx))

	entry := w.db.AccessLog.Query().Where(accesslog.ActionEQ("examination.emergency_found")).OnlyX(ctx)
	w.check(entry.ActingForID != nil && *entry.ActingForID == w.head.id, "the late entry forgot the head")
}
