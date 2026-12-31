package api_test

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/internal/features/notifications"
	"preludehealth/backend/internal/features/patients"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/mailer"
)

type sentEmail struct {
	To      []string
	Subject string
	Text    string
}

// inbox is Resend: it keeps what it was sent, or answers with status.
type inbox struct {
	sent   []sentEmail
	status int
}

func (b *inbox) RoundTrip(r *http.Request) (*http.Response, error) {
	status := b.status
	if status == 0 {
		status = http.StatusOK
		var email sentEmail
		if err := json.NewDecoder(r.Body).Decode(&email); err != nil {
			return nil, err
		}
		b.sent = append(b.sent, email)
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader("{}")), Header: http.Header{}}, nil
}

func (b *inbox) mailer() *mailer.Sender {
	return &mailer.Sender{From: "clinic@example.test", ResendAPIKey: "test", HTTP: &http.Client{Transport: b}}
}

var sixDigits = regexp.MustCompile(`\d{6}`)

func (b *inbox) lastCode() string { return sixDigits.FindString(b.sent[len(b.sent)-1].Text) }

// signingByEmail is an approved roadmap whose patient decides and signs with emailed codes.
func signingByEmail(t *testing.T) (*treated, *inbox, uuid.UUID) {
	p := newApp(t).treat()
	p.patient.Update().ClearContactName().SetAppAgreedAt(p.clinic.Now()).ExecX(ctx)
	mail := &inbox{}
	p.clinic.Consents = patients.Consents{DB: p.db, Clock: p.clinic.Clock, Mailer: mail.mailer(), CodeTTL: 5 * time.Minute}
	return p, mail, p.approved(p.technique("Tập ngồi"))
}

func (t *treated) sendCode(who person, version uuid.UUID, decision string) response {
	t.Helper()
	return t.post(who, "/api/roadmap-versions/"+version.String()+"/signing-codes", M{"decision": decision})
}

func signedWith(p *treated, decision, code string) M {
	body := byCode(p, decision)
	body["otp"] = code
	return body
}

func TestAnEmailedCodeSignsOneDecisionOnce(t *testing.T) {
	p, mail, version := signingByEmail(t)
	desk := p.person(deskMay...)
	p.sendCode(p.account, version, "agreed").want(403)
	p.sendCode(desk, version, "agreed").want(204)
	signer := p.db.Account.GetX(ctx, p.account.id)
	p.check(len(mail.sent) == 1 && mail.sent[0].To[0] == signer.Email, "the code didn't go to the patient")
	p.check(p.logged("treatment_consent.code_sent") == 1, "sending wasn't logged")
	p.sendCode(desk, version, "agreed").refused("code_just_sent")

	code := mail.lastCode()
	p.consent(desk, version, signedWith(p, "refused", code)).want(422)
	body := signedWith(p, "agreed", code)
	p.consent(desk, version, body).want(201).is("treatment_consent.method", "otp")
	p.consent(desk, version, body).want(201)
	p.consent(desk, version, signedWith(p, "agreed", code)).want(422)
	p.wantAgreed(true)
}

func TestAnEmailedCodeStopsAfterThreeWrongGuessesOrWhenItIsOld(t *testing.T) {
	p, mail, version := signingByEmail(t)
	p.sendCode(p.doctor, version, "agreed").want(204)
	code := mail.lastCode()
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 3 {
		p.consent(p.doctor, version, signedWith(p, "agreed", wrong)).want(422)
	}
	p.consent(p.doctor, version, signedWith(p, "agreed", code)).want(422)

	p.ahead += 2 * time.Minute
	p.sendCode(p.doctor, version, "agreed").want(204)
	p.ahead += 6 * time.Minute
	p.consent(p.doctor, version, signedWith(p, "agreed", mail.lastCode())).want(422)
	p.check(p.db.TreatmentConsent.Query().CountX(ctx) == 0, "a bad code signed")
}

func TestACodeOnlyGoesToWhoeverDecidesNow(t *testing.T) {
	p, mail, version := signingByEmail(t)
	mail.status = http.StatusInternalServerError
	p.sendCode(p.doctor, version, "agreed").want(502)
	mail.status = 0
	// The failed email left nothing behind to wait for.
	p.sendCode(p.doctor, version, "agreed").want(204)
	code := mail.lastCode()

	// A relative without an account signs from now on, so neither the old code nor a new one works.
	p.patient.Update().SetContactName("Trần Bình").SetContactKind("relative").ExecX(ctx)
	p.consent(p.doctor, version, signedWith(p, "agreed", code)).want(422)
	p.ahead += 2 * time.Minute
	p.sendCode(p.doctor, version, "agreed").refused("signer_has_no_email")

	p.patient.Update().ClearContactName().ClearContactKind().ExecX(ctx)
	p.db.Account.UpdateOneID(p.account.id).ClearEmailVerifiedAt().ExecX(ctx)
	p.sendCode(p.doctor, version, "agreed").refused("signer_has_no_email")
	p.check(len(mail.sent) == 1, "somebody else got a code")
}

func TestUnreadNoticesAreEmailedOnceWithOnlyTheirTitle(t *testing.T) {
	a := newApp(t)
	mail := &inbox{}
	feature := &notifications.Feature{DB: a.db, Now: a.clinic.Now, Mailer: mail.mailer()}
	reader, busy, unverified := a.person(), a.person(), a.person()
	a.db.Account.UpdateOneID(unverified.id).ClearEmailVerifiedAt().ExecX(ctx)
	tell := func(title string, to ...int64) {
		a.noError(a.clinic.Tell(ctx, a.db, care.Notice{Type: "roadmap.approved", Title: title, Body: "Chi tiết riêng"}, to...))
	}
	a.ahead = -25 * time.Hour
	tell("Quá cũ", busy.id)
	a.ahead = 0
	tell("Lộ trình mới", reader.id, busy.id, unverified.id)
	read := a.get(reader, "/api/me/notifications").want(200).id("notifications.0.id")
	a.put(reader, "/api/me/notifications/"+read.String()+"/read", nil).want(204)

	mail.status = http.StatusTooManyRequests
	a.check(feature.SendEmails(ctx) != nil, "a failed email went unnoticed")
	mail.status = 0
	a.noError(feature.SendEmails(ctx))
	a.noError(feature.SendEmails(ctx))
	a.check(len(mail.sent) == 1, "not exactly one email")
	got := mail.sent[0]
	a.check(got.To[0] == a.db.Account.GetX(ctx, busy.id).Email && got.Subject == "Lộ trình mới", "another email")
	a.check(!strings.Contains(got.Text, "Chi tiết riêng"), "the body of the notice left the application")

	// An address that Resend refuses doesn't hold up the notices after it.
	tell("Địa chỉ hỏng", busy.id)
	mail.status = http.StatusUnprocessableEntity
	a.noError(feature.SendEmails(ctx))
	mail.status = 0
	a.noError(feature.SendEmails(ctx))
	a.check(len(mail.sent) == 1, "a refused email was sent again")
}
