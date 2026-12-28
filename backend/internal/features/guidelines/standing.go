package guidelines

import (
	"context"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guideline"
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

// describe adds to each guideline where it stands in the library.
func (f *Feature) describe(ctx context.Context, rows []*ent.Guideline) ([]DetailsDTO, error) {
	replaced, err := f.replacedOn(ctx, Today())
	if err != nil {
		return nil, err
	}
	drafts, err := f.openDrafts(ctx)
	if err != nil {
		return nil, err
	}
	ids := toDTOs(rows, func(g *ent.Guideline) int64 { return g.ID })
	relations, err := f.DB.GuidelineRelation.Query().
		Where(guidelinerelation.GuidelineIDIn(ids...)).
		Order(ent.Asc(guidelinerelation.FieldID)).
		All(ctx)
	if err != nil {
		return nil, err
	}
	live, err := f.DB.GuidelineRevision.Query().
		Where(guidelinerevision.GuidelineIDIn(ids...), guidelinerevision.StatusEQ(guidelinerevision.StatusPublished)).
		All(ctx)
	if err != nil {
		return nil, err
	}

	out := make([]DetailsDTO, len(rows))
	byID := make(map[int64]*DetailsDTO, len(rows))
	for i, g := range rows {
		out[i] = DetailsDTO{GuidelineDTO: toGuidelineDTO(g), Validity: "in_force", Replaces: []int64{}, Amends: []int64{}, Draft: drafts[g.ID]}
		if g.EffectiveOn.After(Today()) {
			out[i].Validity = "upcoming"
		} else if replaced[g.ID] {
			out[i].Validity = "replaced"
		}
		byID[g.ID] = &out[i]
	}
	for _, relation := range relations {
		if d := byID[relation.GuidelineID]; relation.Kind == guidelinerelation.KindReplaces {
			d.Replaces = append(d.Replaces, relation.TargetID)
		} else {
			d.Amends = append(d.Amends, relation.TargetID)
		}
	}
	for _, revision := range live {
		byID[revision.GuidelineID].Published = true
		byID[revision.GuidelineID].PublishedRevisionID = &revision.ID
	}
	return out, nil
}

// replacedOn finds the guidelines that no longer apply on a day. A replacement may be issued long before it takes
// effect, and until then the old guideline still applies.
func (f *Feature) replacedOn(ctx context.Context, day time.Time) (map[int64]bool, error) {
	relations, err := f.DB.GuidelineRelation.Query().
		Where(
			guidelinerelation.KindEQ(guidelinerelation.KindReplaces),
			guidelinerelation.HasGuidelineWith(guideline.EffectiveOnLTE(day)),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}
	replaced := make(map[int64]bool, len(relations))
	for _, relation := range relations {
		replaced[relation.TargetID] = true
	}
	return replaced, nil
}

// openDrafts returns each guideline's open revision, and how far its review has come.
func (f *Feature) openDrafts(ctx context.Context) (map[int64]*DraftProgress, error) {
	rows, err := f.DB.QueryContext(ctx, `
		SELECT r.guideline_id, r.id, r.status,
			count(b.id) FILTER (WHERE b.status <> 'excluded'),
			count(b.id) FILTER (WHERE b.status = 'approved'),
			r.review_note IS NOT NULL, r.submitted_at, r.publish_requested_at IS NOT NULL
		FROM guideline_revisions r LEFT JOIN guideline_blocks b ON b.revision_id = r.id
		WHERE r.status IN ('draft', 'in_review', 'approved')
		GROUP BY r.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	drafts := make(map[int64]*DraftProgress)
	for rows.Next() {
		var guidelineID int64
		var d DraftProgress
		if err := rows.Scan(&guidelineID, &d.RevisionID, &d.Status, &d.Blocks, &d.Approved,
			&d.HasReviewNote, &d.SubmittedAt, &d.Publishing); err != nil {
			return nil, err
		}
		drafts[guidelineID] = &d
	}
	return drafts, rows.Err()
}
