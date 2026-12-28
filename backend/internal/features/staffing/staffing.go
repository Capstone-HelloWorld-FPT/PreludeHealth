// Package staffing is who treats a patient: therapy orders and the therapists who take them, and changing the main
// doctor.
package staffing

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/internal/features/bookings"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
	Bookings *bookings.Feature
}

func (f *Feature) Register(grp *huma.Group) {
	const orders, changes = "Therapy orders", "Main doctor changes"
	rest.Add(grp, orders, "therapy-orders-list", http.MethodGet, "/therapy-orders", "List therapy orders", 200, f.listOrders)
	rest.Add(grp, orders, "therapy-orders-create", http.MethodPost, "/episodes/{id}/therapy-orders", "Order therapy or an assessment", 201, f.createOrder)
	rest.Add(grp, orders, "therapy-orders-cancel", http.MethodDelete, "/therapy-orders/{id}", "Cancel an order", 204, f.cancelOrder)
	rest.Add(grp, orders, "therapy-orders-candidates", http.MethodGet, "/therapy-orders/{id}/therapist-candidates", "List therapists who can take an order", 200, f.listCandidates)
	rest.Add(grp, orders, "therapy-orders-assign", http.MethodPut, "/therapy-orders/{id}/therapist", "Assign the first therapist", 200, f.assignTherapist)
	rest.Add(grp, orders, "therapy-orders-change-therapist", http.MethodPost, "/therapy-orders/{id}/therapist-changes", "Change the therapist", 201, f.changeTherapist)
	rest.Add(grp, orders, "therapy-orders-handover", http.MethodGet, "/therapy-orders/{id}/handover", "Read the therapist's handover", 200, f.readTherapistHandover)
	rest.Add(grp, orders, "therapy-orders-write-handover", http.MethodPut, "/therapy-orders/{id}/handover", "Write the therapist's handover", 204, f.writeTherapistHandover)

	rest.Add(grp, "Accounts", "clinic-role-get", http.MethodGet, "/accounts/{account}/clinic-role", "Show whether somebody is a doctor or therapist", 200, f.showClinicRole)
	rest.Add(grp, "Accounts", "clinic-role-set", http.MethodPut, "/accounts/{account}/clinic-role", "Make somebody a doctor or therapist", 200, f.setClinicRole)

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
