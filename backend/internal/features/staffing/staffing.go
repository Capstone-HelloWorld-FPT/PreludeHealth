// Package staffing is who treats a patient: therapy orders and the therapists who take them, changing the main
// doctor, and ending the treatment.
package staffing

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/features/treatment"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
	Bookings  *bookings.Feature
	Treatment *treatment.Feature
}

func (f *Feature) Register(grp *huma.Group) {
	const orders, changes = "Therapy orders", "Main doctor changes"
	rest.Add(grp, orders, "therapy-orders-list", http.MethodGet, "/therapy-orders", "List therapy orders", 200, f.listOrders)
	rest.Add(grp, orders, "therapy-orders-create", http.MethodPost, "/episodes/{id}/therapy-orders", "Order therapy or an assessment", 201, f.createOrder)
	rest.Add(grp, orders, "therapy-orders-cancel", http.MethodDelete, "/therapy-orders/{id}", "Cancel an order", 204, f.cancelOrder)
	rest.Add(grp, orders, "therapy-orders-candidates", http.MethodGet, "/therapy-orders/{id}/therapist-candidates", "List therapists who can take an order", 200, f.listCandidates)
	rest.Add(grp, orders, "therapy-orders-assign", http.MethodPut, "/therapy-orders/{id}/therapist", "Assign the first therapist", 200, f.assignTherapist)
	rest.Add(grp, orders, "therapy-orders-request-therapist-change", http.MethodPut, "/therapy-orders/{id}/therapist-change-request", "Ask for another therapist", 200, f.requestTherapistChange)
	rest.Add(grp, orders, "therapy-orders-change-therapist", http.MethodPost, "/therapy-orders/{id}/therapist-changes", "Change the therapist", 201, f.changeTherapist)
	rest.Add(grp, orders, "assessments-get", http.MethodGet, "/therapy-orders/{id}/assessment", "Show an assessment order, the diagnosis and the score", 200, f.showAssessment)
	rest.Add(grp, orders, "assessments-score", http.MethodPost, "/therapy-orders/{id}/assessment", "Score the patient, and complete the order", 201, f.scoreAssessment)
	rest.Add(grp, orders, "therapy-orders-handover", http.MethodGet, "/therapy-orders/{id}/handover", "Read the therapist's handover", 200, f.readTherapistHandover)
	rest.Add(grp, orders, "therapy-orders-write-handover", http.MethodPut, "/therapy-orders/{id}/handover", "Write the therapist's handover", 204, f.writeTherapistHandover)

	rest.Add(grp, "Patients", "episodes-closure", http.MethodGet, "/episodes/{id}/closure", "Show how a treatment ended, or is about to", 200, f.showClosure)
	rest.Add(grp, "Patients", "episodes-close", http.MethodPut, "/episodes/{id}/closure", "End a treatment, or ask to", 200, f.closeEpisode)
	rest.Add(grp, "Patients", "episodes-close-withdraw", http.MethodDelete, "/episodes/{id}/closure", "Go on treating a patient who came back", 204, f.withdrawClosure)
	rest.Add(grp, "Patients", "episodes-close-decide", http.MethodPut, "/episodes/{id}/closure/decision", "Approve or reject ending a treatment early", 200, f.decideClosure)
	rest.Add(grp, "Patients", "episode-closures-list", http.MethodGet, "/episode-closures", "List treatments whose end waits for approval", 200, f.listClosures)
	rest.Add(grp, "Patients", "episodes-hospital-stay", http.MethodPut, "/episodes/{id}/hospital-stay", "Interrupt the treatment for a hospital stay", 204, f.startHospitalStay)
	rest.Add(grp, "Patients", "examinations-hospital-transfer", http.MethodPut, "/examinations/{id}/hospital-transfer", "Interrupt the treatment once the patient of an emergency was taken to hospital", 204, f.recordTransfer)
	rest.Add(grp, "Patients", "episodes-closure-form", http.MethodGet, "/episodes/{id}/closure/form", "Export the closing form", 200, f.exportClosure)
	rest.Add(grp, "Patients", "absence-reviews-record", http.MethodPost, "/episodes/{id}/absence-reviews", "Decide what to do about a patient who stopped coming", 201, f.reviewAbsence)
	rest.Add(grp, "Patients", "absence-reviews-list", http.MethodGet, "/episodes/{id}/absence-reviews", "List those decisions", 200, f.listAbsenceReviews)
	rest.Add(grp, "Patients", "absence-reviews-answer", http.MethodPut, "/absence-reviews/{id}/head-decision", "Answer as the head", 200, f.answerAbsenceReview)
	rest.Add(grp, "Patients", "patients-death-report", http.MethodPut, "/patients/{id}/death-report", "Record news that a patient died", 204, f.reportDeath)
	rest.Add(grp, "Patients", "patients-death-report-withdraw", http.MethodDelete, "/patients/{id}/death-report", "Restore a patient reported dead by mistake", 204, f.withdrawDeathReport)

	rest.Add(grp, "Accounts", "clinic-role-get", http.MethodGet, "/accounts/{account}/clinic-role", "Show whether somebody is a doctor or therapist", 200, f.showClinicRole)
	rest.Add(grp, "Accounts", "clinic-role-set", http.MethodPut, "/accounts/{account}/clinic-role", "Make somebody a doctor or therapist", 200, f.setClinicRole)
	rest.Add(grp, "Accounts", "staff-open-work", http.MethodGet, "/accounts/{account}/open-work", "List what somebody still has to hand over", 200, f.showOpenWork)
	rest.Add(grp, "Accounts", "staff-leave-start", http.MethodPut, "/accounts/{account}/leave", "Record that somebody is leaving", 200, f.startLeave)
	rest.Add(grp, "Accounts", "staff-leave-cancel", http.MethodDelete, "/accounts/{account}/leave", "Keep somebody who stays after all", 200, f.cancelLeave)
	rest.Add(grp, "Accounts", "staff-leave-suspend", http.MethodPut, "/accounts/{account}/leave/suspension", "Stop new bookings of somebody leaving", 200, f.suspendService)
	rest.Add(grp, "Accounts", "staff-leave-complete", http.MethodPut, "/accounts/{account}/leave/completion", "End somebody's work access", 200, f.completeLeave)
	rest.Add(grp, "Accounts", "practice-registrations-list", http.MethodGet, "/accounts/{account}/practice-registration", "List the versions of somebody's practising registration", 200, f.listPracticeRegistrations)
	rest.Add(grp, "Accounts", "practice-registrations-set", http.MethodPut, "/accounts/{account}/practice-registration", "Register what somebody practises, as a new version", 200, f.registerPractice)
	rest.Add(grp, "Accounts", "practice-registrations-complete", http.MethodPut, "/accounts/{account}/practice-registration/completion", "Record that the health authority completed the newest version", 200, f.completePractice)
	rest.Add(grp, "Accounts", "practice-registrations-export", http.MethodGet, "/practice-registrations/export", "Download who practises here, as a CSV file", 200, f.exportPractice)
	rest.Add(grp, "Accounts", "practice-reports-list", http.MethodGet, "/practice-reports", "List what the health authority still has to be told", 200, f.listPracticeReports)
	rest.Add(grp, "Accounts", "practice-reports-send", http.MethodPut, "/practice-reports/{id}", "Record that the health authority was told", 204, f.sendPracticeReport)

	rest.Add(grp, changes, "doctor-changes-list", http.MethodGet, "/assignment-requests", "List requests to change a main doctor", 200, f.listChanges)
	rest.Add(grp, changes, "doctor-changes-request", http.MethodPost, "/episodes/{id}/doctor-change-requests", "Ask for another main doctor", 201, f.requestChange)
	rest.Add(grp, changes, "doctor-changes-get", http.MethodGet, "/assignment-requests/{id}", "Show a request and its handover", 200, f.getChange)
	rest.Add(grp, changes, "doctor-changes-write-handover", http.MethodPut, "/assignment-requests/{id}/handover", "Write the main doctor's handover", 200, f.writeDoctorHandover)
	rest.Add(grp, changes, "doctor-changes-decide", http.MethodPut, "/assignment-requests/{id}/decision", "Approve or reject a request", 200, f.decideChange)
}

type HandoverInput struct {
	rest.ID
	Body struct {
		HandoverNote string `json:"handover_note" minLength:"1" pattern:"\\S"`
	}
}
