package guidelines

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/guidelinerevision"
)

// A guideline takes effect at midnight in Vietnam, wherever the server runs.
var vietnam = time.FixedZone("ICT", 7*60*60)

// Today is the date in Vietnam, where guidelines take effect.
func Today() time.Time {
	now := time.Now().In(vietnam)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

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

type libraryBody struct {
	Guidelines []DetailsDTO `json:"guidelines"`
}

func (f *Feature) list(ctx context.Context, _ int64, _ *struct{}) (*body[libraryBody], error) {
	today := Today()
	rows, err := withLibraryEdges(f.DB.Guideline.Query(), today).
		Order(ent.Desc(guideline.FieldIssuedOn, guideline.FieldID)).All(ctx)
	if err != nil {
		return nil, err
	}
	all, err := f.describe(ctx, rows, today)
	return &body[libraryBody]{libraryBody{all}}, err
}

// RevisionProgress also tells how far publishing has come.
type RevisionProgress struct {
	RevisionDTO
	Chunks         int `json:"chunks"`
	EmbeddedChunks int `json:"embedded_chunks"`
}

type detailsBody struct {
	Guideline DetailsDTO         `json:"guideline"`
	Revisions []RevisionProgress `json:"revisions" doc:"Newest first, without discarded ones"`
}

func (f *Feature) show(ctx context.Context, _ int64, in *IDInput) (*body[detailsBody], error) {
	today := Today()
	g, err := withLibraryEdges(f.DB.Guideline.Query().Where(guideline.IDEQ(in.ID)), today).Only(ctx)
	if err != nil {
		return nil, err
	}
	described, err := f.describe(ctx, []*ent.Guideline{g}, today)
	if err != nil {
		return nil, err
	}
	revisions, err := g.QueryRevisions().
		Where(guidelinerevision.StatusNEQ(guidelinerevision.StatusDiscarded)).
		WithCreator().WithSubmitter().WithReviewRequester().WithApprover().
		Order(ent.Desc(guidelinerevision.FieldNumber)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	progress := toDTOs(revisions, func(r *ent.GuidelineRevision) RevisionProgress {
		return RevisionProgress{RevisionDTO: toRevisionDTO(r)}
	})
	if len(revisions) > 0 {
		revIDs := toDTOs(revisions, func(r *ent.GuidelineRevision) int64 { return r.ID })
		counts, err := f.chunkCounts(ctx, revIDs)
		if err != nil {
			return nil, err
		}
		for i, revision := range revisions {
			c := counts[revision.ID]
			progress[i].Chunks, progress[i].EmbeddedChunks = c.total, c.embedded
		}
	}
	return &body[detailsBody]{detailsBody{described[0], progress}}, nil
}

// withLibraryEdges eager-loads the Ent graph edges needed to describe each guideline's standing.
func withLibraryEdges(q *ent.GuidelineQuery, today time.Time) *ent.GuidelineQuery {
	return q.
		WithRelations(func(rq *ent.GuidelineRelationQuery) {
			rq.Order(ent.Asc(guidelinerelation.FieldID))
		}).
		WithReplacedOrAmendedBy(func(rq *ent.GuidelineRelationQuery) {
			rq.Where(
				guidelinerelation.KindEQ(guidelinerelation.KindReplaces),
				guidelinerelation.HasGuidelineWith(guideline.EffectiveOnLTE(today)),
			)
		}).
		WithRevisions(func(rq *ent.GuidelineRevisionQuery) {
			rq.Where(guidelinerevision.StatusIn(
				guidelinerevision.StatusDraft,
				guidelinerevision.StatusInReview,
				guidelinerevision.StatusApproved,
				guidelinerevision.StatusPublished,
			))
		})
}

// describe builds DetailsDTO from guidelines whose library edges were loaded with withLibraryEdges.
func (f *Feature) describe(ctx context.Context, rows []*ent.Guideline, today time.Time) ([]DetailsDTO, error) {
	if len(rows) == 0 {
		return []DetailsDTO{}, nil
	}
	var openRevIDs []int64
	for _, g := range rows {
		for _, r := range g.Edges.Revisions {
			if r.Status != guidelinerevision.StatusPublished {
				openRevIDs = append(openRevIDs, r.ID)
			}
		}
	}
	blockCounts, err := f.draftBlockCounts(ctx, openRevIDs)
	if err != nil {
		return nil, err
	}

	out := make([]DetailsDTO, len(rows))
	for i, g := range rows {
		d := DetailsDTO{GuidelineDTO: toGuidelineDTO(g), Validity: "in_force", Replaces: []int64{}, Amends: []int64{}}
		if g.EffectiveOn.After(today) {
			d.Validity = "upcoming"
		} else if len(g.Edges.ReplacedOrAmendedBy) > 0 {
			d.Validity = "replaced"
		}
		for _, rel := range g.Edges.Relations {
			if rel.Kind == guidelinerelation.KindReplaces {
				d.Replaces = append(d.Replaces, rel.TargetID)
			} else {
				d.Amends = append(d.Amends, rel.TargetID)
			}
		}
		for _, r := range g.Edges.Revisions {
			if r.Status == guidelinerevision.StatusPublished {
				id := r.ID
				d.Published = true
				d.PublishedRevisionID = &id
			} else {
				counts := blockCounts[r.ID]
				d.Draft = &DraftProgress{
					RevisionID:    r.ID,
					Status:        string(r.Status),
					Blocks:        counts.active,
					Approved:      counts.approved,
					HasReviewNote: r.ReviewNote != nil,
					SubmittedAt:   r.SubmittedAt,
					Publishing:    r.PublishRequestedAt != nil,
				}
			}
		}
		out[i] = d
	}
	return out, nil
}

type draftBlocks struct {
	active   int
	approved int
}

func (f *Feature) draftBlockCounts(ctx context.Context, revisionIDs []int64) (map[int64]draftBlocks, error) {
	if len(revisionIDs) == 0 {
		return nil, nil
	}
	var rows []struct {
		RevisionID int64                 `json:"revision_id"`
		Status     guidelineblock.Status `json:"status"`
		Count      int                   `json:"count"`
	}
	if err := f.DB.GuidelineBlock.Query().
		Where(
			guidelineblock.RevisionIDIn(revisionIDs...),
			guidelineblock.StatusNEQ(guidelineblock.StatusExcluded),
		).
		GroupBy(guidelineblock.FieldRevisionID, guidelineblock.FieldStatus).
		Aggregate(ent.Count()).
		Scan(ctx, &rows); err != nil {
		return nil, err
	}
	out := make(map[int64]draftBlocks, len(revisionIDs))
	for _, r := range rows {
		c := out[r.RevisionID]
		c.active += r.Count
		if r.Status == guidelineblock.StatusApproved {
			c.approved += r.Count
		}
		out[r.RevisionID] = c
	}
	return out, nil
}

type chunkCount struct {
	total    int
	embedded int
}

func (f *Feature) chunkCounts(ctx context.Context, revisionIDs []int64) (map[int64]chunkCount, error) {
	type row struct {
		RevisionID int64 `json:"revision_id"`
		Count      int   `json:"count"`
	}
	var totals []row
	if err := f.DB.GuidelineChunk.Query().
		Where(guidelinechunk.RevisionIDIn(revisionIDs...)).
		GroupBy(guidelinechunk.FieldRevisionID).
		Aggregate(ent.Count()).
		Scan(ctx, &totals); err != nil {
		return nil, err
	}
	var embedded []row
	if err := f.DB.GuidelineChunk.Query().
		Where(guidelinechunk.RevisionIDIn(revisionIDs...), guidelinechunk.EmbeddingModelNotNil()).
		GroupBy(guidelinechunk.FieldRevisionID).
		Aggregate(ent.Count()).
		Scan(ctx, &embedded); err != nil {
		return nil, err
	}
	out := make(map[int64]chunkCount, len(revisionIDs))
	for _, r := range totals {
		c := out[r.RevisionID]
		c.total = r.Count
		out[r.RevisionID] = c
	}
	for _, r := range embedded {
		c := out[r.RevisionID]
		c.embedded = r.Count
		out[r.RevisionID] = c
	}
	return out, nil
}
