package guidelines

import (
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/features/auth"
)

type RevisionDTO struct {
	ID                int64      `json:"id"`
	GuidelineID       int64      `json:"guideline_id"`
	GuidelineFileID   int64      `json:"guideline_file_id"`
	Number            int        `json:"number"`
	Status            string     `json:"status" enum:"draft,in_review,approved,published,archived,discarded"`
	Engine            string     `json:"engine"`
	EngineVersion     *string    `json:"engine_version"`
	BlankPages        []int      `json:"blank_pages"`
	CreatedAt         time.Time  `json:"created_at"`
	CreatedBy         *string    `json:"created_by"`
	SubmittedAt       *time.Time `json:"submitted_at"`
	SubmittedBy       *string    `json:"submitted_by"`
	ReviewNote        *string    `json:"review_note"`
	ReviewRequestedAt *time.Time `json:"review_requested_at"`
	ReviewRequestedBy *string    `json:"review_requested_by"`
	ApprovedAt        *time.Time `json:"approved_at"`
	ApprovedBy        *string    `json:"approved_by"`
	PublishedAt       *time.Time `json:"published_at"`
	Publishing        bool       `json:"publishing" doc:"Being prepared for search, in the background"`
	PublishError      *string    `json:"publish_error"`
}

// toRevisionDTO names the people whose edges are loaded.
func toRevisionDTO(r *ent.GuidelineRevision) RevisionDTO {
	return RevisionDTO{
		ID:                r.ID,
		GuidelineID:       r.GuidelineID,
		GuidelineFileID:   r.GuidelineFileID,
		Number:            r.Number,
		Status:            string(r.Status),
		Engine:            r.Engine,
		EngineVersion:     r.EngineVersion,
		BlankPages:        r.BlankPages,
		CreatedAt:         r.CreatedAt,
		CreatedBy:         nameOf(r.Edges.Creator),
		SubmittedAt:       r.SubmittedAt,
		SubmittedBy:       nameOf(r.Edges.Submitter),
		ReviewNote:        r.ReviewNote,
		ReviewRequestedAt: r.ReviewRequestedAt,
		ReviewRequestedBy: nameOf(r.Edges.ReviewRequester),
		ApprovedAt:        r.ApprovedAt,
		ApprovedBy:        nameOf(r.Edges.Approver),
		PublishedAt:       r.PublishedAt,
		Publishing:        r.PublishRequestedAt != nil,
		PublishError:      r.PublishError,
	}
}

func nameOf(account *ent.Account) *string {
	if account == nil {
		return nil
	}
	name := auth.FullName(account)
	return &name
}

type revisionBody struct {
	Revision RevisionDTO `json:"revision"`
}
