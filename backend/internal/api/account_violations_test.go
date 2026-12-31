package api_test

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
)

func violation(category string) M {
	return M{"client_key": uuid.New(), "category": category, "reason": "Đăng lời lẽ xúc phạm", "evidence": "Ảnh chụp ngày 1/12"}
}

func violationsPath(id int64) string { return fmt.Sprintf("/api/accounts/%d/violations", id) }

func TestTheSecondViolationLocksAnAccountUntilItIsUnlocked(t *testing.T) {
	a := newApp(t)
	mail, _ := invitingBy(a)
	admin, owner := a.person(rbac.AccountsUpdate), a.person()
	email := a.db.Account.GetX(ctx, owner.id).Email
	path := violationsPath(owner.id)
	signIn := func() response {
		return a.send("POST", "/api/auth/session", "", M{"email": email, "password": password})
	}

	a.post(owner, path, violation("terms")).want(403)
	a.get(owner, path).want(403)
	noEvidence := violation("terms")
	noEvidence["evidence"] = " "
	a.post(admin, path, noEvidence).want(422)
	a.post(admin, violationsPath(admin.id), violation("unshared_data")).refused("staff_account")

	first := violation("terms")
	warned := a.post(admin, path, first).want(201).is("violation.outcome", "warned").id("violation.id")
	// The same request again isn't the second violation.
	a.post(admin, path, first).want(201).is("violation.outcome", "warned")
	a.check(a.hears(owner, "account.warned") == 1 && len(mail.sent) == 0, "not warned once")
	a.get(owner, "/api/auth/me").want(200)
	a.put(admin, path+"/"+warned.String()+"/unlock", M{"ground": "promised", "note": "x"}).refused("wrong_state")

	locked := a.post(admin, path, violation("terms")).want(201).is("violation.outcome", "locked").
		is("violation.is_emailed", true).id("violation.id")
	a.check(len(mail.sent) == 1 && strings.Contains(mail.sent[0].Text, "xúc phạm") && strings.Contains(mail.sent[0].Text, "khiếu nại"),
		"the owner wasn't emailed why and how to complain")
	a.check(!strings.Contains(mail.sent[0].Text, "Ảnh chụp"), "the evidence was emailed")
	a.get(owner, "/api/auth/me").want(401)
	signIn().want(401)
	a.post(admin, path, violation("terms")).refused("suspended")

	unlock := path + "/" + locked.String() + "/unlock"
	a.put(owner, unlock, M{"ground": "promised", "note": "Đã cam kết"}).want(401)
	a.put(admin, violationsPath(admin.id)+"/"+locked.String()+"/unlock", M{"ground": "promised", "note": "x"}).want(404)
	a.put(admin, unlock, M{"ground": "promised", "note": "Đã cam kết"}).want(200).is("violation.unlock_ground", "promised")
	a.check(a.logged("account.warned") == 1 && a.logged("account.locked") == 1 && a.logged("account.unlocked") == 1, "not logged once each")
	// The old session stays ended.
	a.get(owner, "/api/auth/me").want(401)
	signIn().want(200)
	a.get(admin, path).want(200).has("violations", 2).is("violations.0.outcome", "locked")

	// A promise was broken, so there is no second warning.
	a.post(admin, path, violation("terms")).want(201).is("violation.outcome", "locked")
}

func TestASeriousViolationLocksAtOnceEvenWhenTheEmailFails(t *testing.T) {
	a := newApp(t)
	mail, _ := invitingBy(a)
	admin, owner := a.person(rbac.AccountsUpdate), a.person()
	path := violationsPath(owner.id)
	mail.status = http.StatusInternalServerError
	locked := a.post(admin, path, violation("others_account")).want(201).is("violation.outcome", "locked").
		is("violation.is_emailed", false).id("violation.id")
	a.get(owner, "/api/auth/me").want(401)

	// The complaint was right, so that one doesn't count.
	a.put(admin, path+"/"+locked.String()+"/unlock", M{"ground": "complaint_upheld", "note": "Nhầm người"}).want(200)
	a.post(admin, path, violation("terms")).want(201).is("violation.outcome", "warned")
}

func TestTwoViolationsAtOnceAreAWarningAndALock(t *testing.T) {
	a := newApp(t)
	invitingBy(a)
	admin, owner := a.person(rbac.AccountsUpdate), a.person()
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { a.post(admin, violationsPath(owner.id), violation("terms")) })
	}
	wg.Wait()
	a.check(a.logged("account.warned") == 1 && a.logged("account.locked") == 1, "not one warning and one lock")
}

func TestALockedPatientIsPhonedAndKeepsTheirTreatment(t *testing.T) {
	p := treatWithNumbers(t)
	patient := p.db.Patient.GetX(ctx, p.patient.ID)
	tell := func() bool {
		isTold, err := p.clinic.TellPatientSide(ctx, p.db, patient, care.ScheduleGroup, care.Notice{Type: "test", Title: "x", Body: "x"})
		p.noError(err)
		return isTold
	}
	p.check(tell(), "the patient isn't told in the application")
	p.db.Account.UpdateOneID(p.account.id).SetStatus(account.StatusSuspended).ExecX(ctx)
	p.check(!tell(), "a locked patient counts as told")
	p.book(p.openSlotAt(p.doctor, care.StartOf(p.clinic.Today().AddDate(0, 0, 3)).Add(8*hours)))
}
