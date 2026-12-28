package guidelines

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"entgo.io/ent/dialect/sql/sqlgraph"
	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
	"preludehealth/backend/ent/guidelineblock"
	"preludehealth/backend/ent/guidelinefile"
	"preludehealth/backend/ent/guidelinerelation"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
)

// A guideline takes effect at midnight in Vietnam, wherever the server runs.
var vietnam = time.FixedZone("ICT", 7*60*60)

// Today is the date in Vietnam, where guidelines take effect.
func Today() time.Time {
	now := time.Now().In(vietnam)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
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

type SaveInput struct {
	DocumentNumber string  `json:"document_number" minLength:"1" maxLength:"50"`
	Title          string  `json:"title" minLength:"1" maxLength:"500"`
	Kind           string  `json:"kind" enum:"treatment,procedure"`
	IssuedOn       string  `json:"issued_on" format:"date"`
	EffectiveOn    *string `json:"effective_on,omitempty" nullable:"true" format:"date" doc:"The issue date when left out, as most decrees take effect once signed"`
	Replaces       []int64 `json:"replaces,omitempty" maxItems:"20" uniqueItems:"true"`
	Amends         []int64 `json:"amends,omitempty" maxItems:"20" uniqueItems:"true"`
}

// details is a SaveInput that passed validation.
type details struct {
	number, title     string
	kind              guideline.Kind
	issued, effective time.Time
	replaces, amends  []int64
}

func (in SaveInput) parse() (*details, error) {
	number, ok := NormalizeNumber(in.DocumentNumber)
	if !ok {
		return nil, invalid("document_number", "Enter the decree's number, such as 3109/QĐ-BYT.")
	}
	title := NormalizeText(in.Title)
	if title == "" {
		return nil, invalid("title", "Enter the guideline's title.")
	}
	issued, err := time.Parse(time.DateOnly, in.IssuedOn)
	if err != nil {
		return nil, invalid("issued_on", "Enter a date.")
	}
	effective := issued
	if in.EffectiveOn != nil {
		if effective, err = time.Parse(time.DateOnly, *in.EffectiveOn); err != nil || effective.Before(issued) {
			return nil, invalid("effective_on", "A guideline can't take effect before it is issued.")
		}
	}
	for _, target := range in.Amends {
		if slices.Contains(in.Replaces, target) {
			return nil, invalid("amends", "A guideline can't both replace and amend the same decree.")
		}
	}
	return &details{number, title, guideline.Kind(in.Kind), issued, effective, in.Replaces, in.Amends}, nil
}

func (f *Feature) create(ctx context.Context, actor int64, in SaveInput) (*ent.Guideline, error) {
	d, err := in.parse()
	if err != nil {
		return nil, err
	}
	return db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Guideline, error) {
		g, err := tx.Guideline.Create().
			SetDocumentNumber(d.number).
			SetTitle(d.title).
			SetKind(d.kind).
			SetIssuedOn(d.issued).
			SetIssuedYear(d.issued.Year()).
			SetEffectiveOn(d.effective).
			SetCreatedBy(actor).
			Save(ctx)
		if err != nil {
			return nil, duplicateNumber(err)
		}
		if err := saveRelations(ctx, tx, g.ID, d); err != nil {
			return nil, err
		}
		return g, audit.By(actor, "guideline.created").On("guideline", g.ID).Record(ctx, tx.Client())
	})
}

func (f *Feature) update(ctx context.Context, actor, id int64, in SaveInput) (*ent.Guideline, error) {
	d, err := in.parse()
	if err != nil {
		return nil, err
	}
	if slices.Contains(d.replaces, id) {
		return nil, invalid("replaces", "A guideline can't replace itself.")
	}
	if slices.Contains(d.amends, id) {
		return nil, invalid("amends", "A guideline can't amend itself.")
	}
	return db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Guideline, error) {
		g, err := tx.Guideline.UpdateOneID(id).
			SetDocumentNumber(d.number).
			SetTitle(d.title).
			SetKind(d.kind).
			SetIssuedOn(d.issued).
			SetIssuedYear(d.issued.Year()).
			SetEffectiveOn(d.effective).
			Save(ctx)
		if err != nil {
			return nil, duplicateNumber(err)
		}
		if _, err := tx.GuidelineRelation.Delete().Where(guidelinerelation.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return nil, err
		}
		if err := saveRelations(ctx, tx, id, d); err != nil {
			return nil, err
		}
		return g, audit.By(actor, "guideline.updated").On("guideline", id).Record(ctx, tx.Client())
	})
}

// duplicateNumber: two admins may add the same decree at once, so the database has the last word.
func duplicateNumber(err error) error {
	if sqlgraph.IsUniqueConstraintError(err) {
		return invalid("document_number", "This decree has already been added for that year.")
	}
	return err
}

func saveRelations(ctx context.Context, tx *ent.Tx, id int64, d *details) error {
	var rows []*ent.GuidelineRelationCreate
	add := func(field string, kind guidelinerelation.Kind, targets []int64) error {
		found, err := tx.Guideline.Query().Where(guideline.IDIn(targets...)).Count(ctx)
		if err != nil {
			return err
		}
		if found != len(targets) {
			return invalid(field, "One of these guidelines no longer exists.")
		}
		for _, target := range targets {
			rows = append(rows, tx.GuidelineRelation.Create().SetGuidelineID(id).SetTargetID(target).SetKind(kind))
		}
		return nil
	}
	if err := add("replaces", guidelinerelation.KindReplaces, d.replaces); err != nil {
		return err
	}
	if err := add("amends", guidelinerelation.KindAmends, d.amends); err != nil {
		return err
	}
	return tx.GuidelineRelation.CreateBulk(rows...).Exec(ctx)
}

// destroy is for guidelines added by mistake. One with a draft or a published past is kept: discard the draft or
// archive it instead.
func (f *Feature) destroy(ctx context.Context, actor, id int64) error {
	var files []*ent.GuidelineFile
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		g, err := tx.Guideline.Query().Where(guideline.IDEQ(id)).ForUpdate().Only(ctx)
		if err != nil {
			return err
		}
		inUse, err := tx.GuidelineRevision.Query().
			Where(guidelinerevision.GuidelineIDEQ(id), guidelinerevision.StatusNEQ(guidelinerevision.StatusDiscarded)).
			Exist(ctx)
		if err != nil {
			return err
		}
		if inUse {
			return huma.Error409Conflict(g.DocumentNumber + " has a draft or was published, so it can't be deleted.")
		}
		named, err := tx.GuidelineRelation.Query().Where(guidelinerelation.TargetIDEQ(id)).Exist(ctx)
		if err != nil {
			return err
		}
		if named {
			return huma.Error409Conflict(fmt.Sprintf("Another guideline replaces or amends %s. Edit that one first.", g.DocumentNumber))
		}

		if _, err := tx.GuidelineRevision.Delete().Where(guidelinerevision.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return err
		}
		if files, err = tx.GuidelineFile.Query().Where(guidelinefile.GuidelineIDEQ(id)).All(ctx); err != nil {
			return err
		}
		if _, err := tx.GuidelineFile.Delete().Where(guidelinefile.GuidelineIDEQ(id)).Exec(ctx); err != nil {
			return err
		}
		if err := tx.Guideline.DeleteOne(g).Exec(ctx); err != nil {
			return err
		}
		return audit.By(actor, "guideline.deleted").On("guideline", id).
			With(map[string]any{"document_number": g.DocumentNumber}).Record(ctx, tx.Client())
	})
	if err != nil {
		return err
	}
	for _, file := range files {
		// The guideline is gone either way; a PDF left behind is only wasted space.
		if err := f.Files.Delete(ctx, fileKey(file.Sha256)); err != nil {
			slog.ErrorContext(ctx, "guideline file could not be deleted", "sha256", file.Sha256, "err", err)
		}
	}
	return nil
}
