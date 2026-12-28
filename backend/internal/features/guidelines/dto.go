package guidelines

import (
	"time"

	"github.com/google/uuid"

	"preludehealth/backend/ent"
	fauth "preludehealth/backend/internal/features/auth"
)

type GuidelineDTO struct {
	ID             int64     `json:"id"`
	DocumentNumber string    `json:"document_number"`
	Title          string    `json:"title"`
	Kind           string    `json:"kind"`
	IssuedOn       string    `json:"issued_on" format:"date"`
	EffectiveOn    string    `json:"effective_on" format:"date"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func toGuidelineDTO(g *ent.Guideline) GuidelineDTO {
	return GuidelineDTO{
		ID:             g.ID,
		DocumentNumber: g.DocumentNumber,
		Title:          g.Title,
		Kind:           string(g.Kind),
		IssuedOn:       g.IssuedOn.Format(time.DateOnly),
		EffectiveOn:    g.EffectiveOn.Format(time.DateOnly),
		CreatedAt:      g.CreatedAt,
		UpdatedAt:      g.UpdatedAt,
	}
}

// DetailsDTO is a guideline with where it stands in the library.
type DetailsDTO struct {
	GuidelineDTO
	Validity            string         `json:"validity" enum:"upcoming,in_force,replaced"`
	Replaces            []int64        `json:"replaces" doc:"The guidelines it replaces"`
	Amends              []int64        `json:"amends" doc:"The guidelines it amends"`
	Draft               *DraftProgress `json:"draft" doc:"Its open revision, if any"`
	Published           bool           `json:"published" doc:"Whether search finds it, once it is in force"`
	PublishedRevisionID *int64         `json:"published_revision_id"`
}

type DraftProgress struct {
	RevisionID    int64      `json:"revision_id"`
	Status        string     `json:"status" enum:"draft,in_review,approved"`
	Blocks        int        `json:"blocks" doc:"Without excluded ones: there is nothing left to do about them"`
	Approved      int        `json:"approved"`
	HasReviewNote bool       `json:"has_review_note"`
	SubmittedAt   *time.Time `json:"submitted_at"`
	Publishing    bool       `json:"publishing"`
}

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

// RevisionProgress also tells how far publishing has come.
type RevisionProgress struct {
	RevisionDTO
	Chunks         int `json:"chunks"`
	EmbeddedChunks int `json:"embedded_chunks"`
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
	name := fauth.FullName(account)
	return &name
}

type FileDTO struct {
	ID           int64  `json:"id"`
	SHA256       string `json:"sha256"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
	PageCount    int    `json:"page_count"`
}

func toFileDTO(f *ent.GuidelineFile) FileDTO {
	return FileDTO{ID: f.ID, SHA256: f.Sha256, OriginalName: f.OriginalName, SizeBytes: f.SizeBytes, PageCount: f.PageCount}
}

type BlockDTO struct {
	ID                uuid.UUID  `json:"id"`
	RevisionID        int64      `json:"revision_id"`
	Page              int        `json:"page"`
	Position          int        `json:"position"`
	Kind              string     `json:"kind"`
	BBox              [4]float64 `json:"bbox" doc:"[x1, y1, x2, y2], as fractions of the page"`
	RawMarkdown       string     `json:"raw_markdown" doc:"What the extractor read"`
	Markdown          string     `json:"markdown"`
	Status            string     `json:"status" enum:"pending,approved,excluded"`
	ContinuesPrevious *bool      `json:"continues_previous" doc:"Null lets the outline decide"`
	LockVersion       int        `json:"lock_version"`
	EditedBy          *int64     `json:"edited_by"`
	ReviewedBy        *int64     `json:"reviewed_by"`
	ReviewedAt        *time.Time `json:"reviewed_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

func toBlockDTO(b *ent.GuidelineBlock) BlockDTO {
	return BlockDTO{
		ID:                b.ID,
		RevisionID:        b.RevisionID,
		Page:              b.Page,
		Position:          b.Position,
		Kind:              string(b.Kind),
		BBox:              b.Bbox,
		RawMarkdown:       b.RawMarkdown,
		Markdown:          b.Markdown,
		Status:            string(b.Status),
		ContinuesPrevious: b.ContinuesPrevious,
		LockVersion:       b.LockVersion,
		EditedBy:          b.EditedBy,
		ReviewedBy:        b.ReviewedBy,
		ReviewedAt:        b.ReviewedAt,
		UpdatedAt:         b.UpdatedAt,
	}
}

type ClaimDTO struct {
	UserID    int64     `json:"user_id"`
	UserName  string    `json:"user_name"`
	FirstPage int       `json:"first_page"`
	LastPage  int       `json:"last_page"`
	ExpiresAt time.Time `json:"expires_at"`
}

func toDTOs[T, D any](rows []T, convert func(T) D) []D {
	out := make([]D, len(rows))
	for i, row := range rows {
		out[i] = convert(row)
	}
	return out
}
