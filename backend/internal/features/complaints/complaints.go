package complaints

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/complaint"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rest"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	const tag = "Complaints"
	rest.Add(grp, tag, "my-complaints-send", http.MethodPost, "/me/complaints", "Send a complaint", 201, f.send)
	rest.Add(grp, tag, "my-complaints-list", http.MethodGet, "/me/complaints", "List the complaints I sent", 200, f.listMine)
	rest.Add(grp, tag, "complaints-receive", http.MethodPost, "/complaints", "Record a complaint taken at the desk or by phone", 201, f.receive)
	rest.Add(grp, tag, "complaints-list", http.MethodGet, "/complaints", "List the complaints I may follow", 200, f.list)
	rest.Add(grp, tag, "complaints-show", http.MethodGet, "/complaints/{id}", "Open a complaint", 200, f.show)
	rest.Add(grp, tag, "complaints-acknowledge", http.MethodPut, "/complaints/{id}/acknowledgement", "Record that the sender was told it arrived", 204, f.acknowledge)
	rest.Add(grp, tag, "complaints-route", http.MethodPut, "/complaints/{id}/routing", "Move a complaint to other people", 204, f.route)
	rest.Add(grp, tag, "complaints-extend", http.MethodPut, "/complaints/{id}/extension", "Promise a later day for the answer", 204, f.extend)
	rest.Add(grp, tag, "complaints-answer", http.MethodPut, "/complaints/{id}/answer", "Answer a complaint", 204, f.answer)
}

type ComplaintDTO struct {
	ID               uuid.UUID            `json:"id"`
	Channel          string               `json:"channel" enum:"app,counter,phone"`
	Category         string               `json:"category" enum:"clinical,administrative"`
	ReceivedOn       string               `json:"received_on" format:"date"`
	AckDueOn         string               `json:"ack_due_on" format:"date"`
	AnswerDueOn      string               `json:"answer_due_on" format:"date" doc:"The first day promised for an answer"`
	ExtendedDueOn    *string              `json:"extended_due_on" format:"date" doc:"The day promised since, when there is one"`
	Status           string               `json:"status" enum:"received,acknowledged,answered"`
	IsOverdue        bool                 `json:"is_overdue"`
	NeedsPaperAnswer bool                 `json:"needs_paper_answer" doc:"Nobody in the application may answer it"`
	Actions          []string             `json:"actions" enum:"acknowledge,answer,reroute,extend" doc:"What the caller may do now"`
	Details          *ComplaintDetailsDTO `json:"details,omitempty" doc:"Left out unless the caller may read the complaint"`
}

type ComplaintDetailsDTO struct {
	IsAboutHead         bool             `json:"is_about_head"`
	SenderName          string           `json:"sender_name"`
	SenderPhone         *string          `json:"sender_phone"`
	CanTellInApp        bool             `json:"can_tell_in_app" doc:"The sender has an account that may sign in"`
	Patient             *care.PatientRef `json:"patient,omitempty"`
	Content             string           `json:"content"`
	AcknowledgedAt      *time.Time       `json:"acknowledged_at"`
	AcknowledgedVia     *string          `json:"acknowledged_via" enum:"app,phone,paper"`
	AcknowledgedBy      *string          `json:"acknowledged_by" doc:"Null when the application did it"`
	AcknowledgedByTitle *care.Title      `json:"acknowledged_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	ExtensionReason     *string          `json:"extension_reason"`
	ExtensionToldVia    *string          `json:"extension_told_via" enum:"app,phone,paper"`
	ExtendedAt          *time.Time       `json:"extended_at"`
	Answer              *string          `json:"answer" doc:"Null when the answer was a letter written elsewhere"`
	AnsweredAt          *time.Time       `json:"answered_at"`
	AnsweredVia         *string          `json:"answered_via" enum:"app,phone,paper"`
	AnsweredBy          *string          `json:"answered_by" doc:"Who wrote the answer, or who recorded the letter when answer is null"`
	AnsweredByTitle     *care.Title      `json:"answered_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	ReroutedAt          *time.Time       `json:"rerouted_at"`
	ReroutedBy          *string          `json:"rerouted_by"`
	ReroutedByTitle     *care.Title      `json:"rerouted_by_title" enum:"head,second_approver,doctor,therapist,reception,admin"`
	RerouteReason       *string          `json:"reroute_reason" doc:"The sender gets it only if it was written for them to read"`
	AnsweringRole       string           `json:"answering_role" enum:"head,second_approver,admin,nobody" doc:"Who answers it, or did. Nobody in the application when a letter does"`
	SentAt              time.Time        `json:"sent_at" doc:"When it was sent, or recorded at the desk"`
	WantedVia           *string          `json:"wanted_via" enum:"app,phone,paper" doc:"Null when the sender wasn't asked"`
	WantedContact       *string          `json:"wanted_contact" doc:"The number to call, or the address to write to"`
	OtherViaReason      *string          `json:"other_via_reason" doc:"Why the answer didn't go the way the sender asked"`
	Handling            *HandlingDTO     `json:"handling,omitempty" doc:"Only when somebody else than the sender opens it"`
}

type complaintBody struct {
	Complaint ComplaintDTO `json:"complaint"`
}

type complaintsBody struct {
	Complaints []ComplaintDTO `json:"complaints" doc:"Newest first"`
	NextCursor *string        `json:"next_cursor"`
	Calendar   string         `json:"calendar" enum:"none,sample,clinic" doc:"Which days off new deadlines skip"`

	AnswerWorkingDays *int    `json:"answer_working_days" doc:"How long a new complaint waits for its answer at most"`
	KnownPhone        *string `json:"known_phone,omitempty" doc:"On the sender's own list: the number on their record"`
}

func currentDue(filed *ent.Complaint) time.Time {
	if filed.ExtendedDueOn != nil {
		return *filed.ExtendedDueOn
	}
	return filed.AnswerDueOn
}

func (f *Feature) isOverdue(filed *ent.Complaint) bool {
	switch filed.Status {
	case complaint.StatusAnswered:
		return false
	case complaint.StatusReceived:
		return f.IsOverdue(filed.AckDueOn) || f.IsOverdue(currentDue(filed))
	default:
		return f.IsOverdue(currentDue(filed))
	}
}

func (f *Feature) calendarKind(ctx context.Context) (string, error) {
	switch calendar := f.DaysOff.(type) {
	case interface{ IsSample() bool }:
		return "sample", nil
	case interface {
		IsEntered(ctx context.Context, db *ent.Client) (bool, error)
	}:
		isEntered, err := calendar.IsEntered(ctx, f.DB)
		if err != nil || !isEntered {
			return "none", err
		}
		return "clinic", nil
	default:
		return "none", nil
	}
}

func text[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	written := string(*value)
	return &written
}
