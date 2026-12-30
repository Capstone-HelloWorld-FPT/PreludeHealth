package datarequests

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/datarequest"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/storage"
)

type Feature struct {
	*care.Clinic
	Avatars *storage.S3
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Data requests"
	rest.Add(grp, tag, "my-data-requests-options", http.MethodGet, "/me/data-requests/options", "List whose data I may ask about", 200, f.options)
	rest.Add(grp, tag, "my-data-requests-send", http.MethodPost, "/me/data-requests", "Ask about personal data", 201, f.send)
	rest.Add(grp, tag, "my-data-requests-list", http.MethodGet, "/me/data-requests", "List the data requests I made", 200, f.listMine)
	rest.Add(grp, tag, "data-requests-receive", http.MethodPost, "/data-requests", "Record a data request taken at the desk", 201, f.receive)
	rest.Add(grp, tag, "data-requests-list", http.MethodGet, "/data-requests", "List the data requests I may follow", 200, f.list)
	rest.Add(grp, tag, "data-requests-show", http.MethodGet, "/data-requests/{id}", "Open a data request", 200, f.show)
	rest.Add(grp, tag, "data-requests-acknowledge", http.MethodPut, "/data-requests/{id}/acknowledgement", "Say how a data request will be done", 204, f.acknowledge)
	rest.Add(grp, tag, "data-requests-reassign", http.MethodPut, "/data-requests/{id}/handler", "Pass a data request to other people", 204, f.reassign)
	rest.Add(grp, tag, "data-requests-extend", http.MethodPut, "/data-requests/{id}/extension", "Promise a later day for a data request", 204, f.extend)
	rest.Add(grp, tag, "data-requests-answer", http.MethodPut, "/data-requests/{id}/answer", "Answer a data request", 204, f.answer)
}

type DataRequestDTO struct {
	ID                uuid.UUID `json:"id"`
	Channel           string    `json:"channel" enum:"app,counter"`
	Subject           string    `json:"subject" enum:"patient,account" doc:"Whose data it is about"`
	Kind              string    `json:"kind" enum:"access,correct,provide,restrict,object,erase"`
	About             string    `json:"about" enum:"administrative,clinical,account,files"`
	ReceivedOn        string    `json:"received_on" format:"date"`
	AckDueOn          string    `json:"ack_due_on" format:"date"`
	DueOn             string    `json:"due_on" format:"date" doc:"The day the law gives"`
	NeedsOutsideParty bool      `json:"needs_outside_party"`
	ExtendedDueOn     *string   `json:"extended_due_on" format:"date" doc:"The day promised since, when there is one"`
	Status            string    `json:"status" enum:"received,in_progress,answered"`
	Handler           string    `json:"handler" enum:"reception,main_doctor,admin"`
	IsOverdue         bool      `json:"is_overdue"`
	Actions           []string  `json:"actions" enum:"acknowledge,reassign,extend,answer" doc:"What the caller may do now"`
	ExtendableUntil   *string   `json:"extendable_until" format:"date" doc:"The last day the caller may extend to"`

	Details *DataRequestDetailsDTO `json:"details,omitempty" doc:"Left out unless the caller may read the request"`
}

type DataRequestDetailsDTO struct {
	RequesterKind         string           `json:"requester_kind" enum:"patient,representative,account_owner"`
	RequesterName         string           `json:"requester_name"`
	CanTellInApp          bool             `json:"can_tell_in_app" doc:"The requester has an account that may sign in and may still read the answer"`
	Patient               *care.PatientRef `json:"patient,omitempty"`
	Account               *care.AccountRef `json:"account,omitempty"`
	Content               string           `json:"content"`
	Plan                  *string          `json:"plan" doc:"How the clinic said it will do it"`
	AcknowledgedAt        *time.Time       `json:"acknowledged_at"`
	AcknowledgedVia       *string          `json:"acknowledged_via" enum:"app,phone,paper"`
	AcknowledgedBy        *string          `json:"acknowledged_by"`
	AcknowledgedByTitle   *care.Title      `json:"acknowledged_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	ExtensionReason       *string          `json:"extension_reason"`
	ExtensionToldVia      *string          `json:"extension_told_via" enum:"app,phone,paper"`
	ExtendedAt            *time.Time       `json:"extended_at"`
	Outcome               *string          `json:"outcome" enum:"done,partly_done,refused"`
	Answer                *string          `json:"answer"`
	AnsweredAt            *time.Time       `json:"answered_at"`
	AnsweredVia           *string          `json:"answered_via" enum:"app,phone,paper"`
	AnsweredBy            *string          `json:"answered_by"`
	AnsweredByTitle       *care.Title      `json:"answered_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	HandlerChangedAt      *time.Time       `json:"handler_changed_at"`
	HandlerChangedBy      *string          `json:"handler_changed_by"`
	HandlerChangedByTitle *care.Title      `json:"handler_changed_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	HandlerReason         *string          `json:"handler_reason" doc:"The requester gets it only if it was written for them to read"`
	HandlerRole           string           `json:"handler_role" enum:"reception,main_doctor,head,admin" doc:"Who handles it now. The head does when there is no main doctor"`
	MainDoctor            *string          `json:"main_doctor" doc:"Their name today, only while handler_role is main_doctor"`
	SentAt                time.Time        `json:"sent_at" doc:"When it was sent, or recorded at the desk"`

	Kept     []KeptPartDTO `json:"kept" doc:"What an erasure leaves and why"`
	Erased   []string      `json:"erased" enum:"avatar"`
	Erasable []string      `json:"erasable" enum:"avatar" doc:"What the caller may erase with the answer"`
}

type dataRequestBody struct {
	DataRequest DataRequestDTO `json:"data_request"`
}

type dataRequestsBody struct {
	DataRequests []DataRequestDTO `json:"data_requests" doc:"Newest first"`
	NextCursor   *string          `json:"next_cursor"`
}

func currentDue(filed *ent.DataRequest) time.Time {
	if filed.ExtendedDueOn != nil {
		return *filed.ExtendedDueOn
	}
	return filed.DueOn
}

func (f *Feature) isOverdue(filed *ent.DataRequest) bool {
	switch filed.Status {
	case datarequest.StatusAnswered:
		return false
	case datarequest.StatusReceived:
		return f.IsOverdue(filed.AckDueOn) || f.IsOverdue(currentDue(filed))
	default:
		return f.IsOverdue(currentDue(filed))
	}
}

func text[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	written := string(*value)
	return &written
}
