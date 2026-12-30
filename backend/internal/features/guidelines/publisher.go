package guidelines

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/guidelinechunk"
	"preludehealth/backend/ent/guidelinerevision"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/db"
)

const (
	chunksPerRequest = 16
	publisherPeriod  = 3 * time.Second
	// refreshPause keeps a model that is down from being asked again every few seconds.
	refreshPause = 10 * time.Minute
)

// Publisher prepares requested revisions for search in the background, then publishes them. What is left to do is in
// the database, so it goes on where it stopped when the server restarts. Two servers may run one during a deployment:
// at worst they embed the same chunks twice.
type Publisher struct {
	DB       *ent.Client
	Embedder *Embedder
	// Retries are the waits before trying a failed revision again.
	Retries  []time.Duration
	OnChange func(context.Context)

	nextRefresh time.Time
}

func (p *Publisher) Run(ctx context.Context) {
	ticker := time.NewTicker(publisherPeriod)
	defer ticker.Stop()
	for {
		if err := p.Work(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "guideline publisher failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Work publishes every requested revision.
func (p *Publisher) Work(ctx context.Context) error {
	requested, err := p.DB.GuidelineRevision.Query().
		Where(guidelinerevision.PublishRequestedAtNotNil()).
		Order(ent.Asc(guidelinerevision.FieldPublishRequestedAt)).
		All(ctx)
	if err != nil {
		return err
	}
	for _, revision := range requested {
		if err := p.publish(ctx, revision); err != nil {
			return err
		}
	}
	return p.refresh(ctx)
}

func (p *Publisher) publish(ctx context.Context, revision *ent.GuidelineRevision) error {
	for attempt := 0; ; attempt++ {
		err := p.embedAll(ctx, revision.ID)
		if err == nil {
			return p.swapIn(ctx, revision.ID)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		slog.ErrorContext(ctx, "guideline revision could not be embedded", "revision_id", revision.ID, "err", err)
		if attempt == len(p.Retries) {
			return revision.Update().
				ClearPublishRequestedAt().
				SetPublishError("Không kết nối được mô hình nhúng hoặc phản hồi không hợp lệ.").
				Exec(ctx)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(p.Retries[attempt]):
		}
	}
}

// refresh embeds published chunks again after EMBEDDINGS_MODEL changed. Until then search finds them by words only.
func (p *Publisher) refresh(ctx context.Context) error {
	if time.Now().Before(p.nextRefresh) {
		return nil
	}
	stale, err := p.DB.GuidelineRevision.Query().
		Where(guidelinerevision.StatusEQ(guidelinerevision.StatusPublished), guidelinerevision.HasChunksWith(p.notEmbedded())).
		IDs(ctx)
	if err != nil {
		return err
	}
	for _, id := range stale {
		if err := p.embedAll(ctx, id); err != nil {
			p.nextRefresh = time.Now().Add(refreshPause)
			return err
		}
	}
	return nil
}

func (p *Publisher) embedAll(ctx context.Context, revisionID int64) error {
	revision, err := p.DB.GuidelineRevision.Query().
		Where(guidelinerevision.IDEQ(revisionID)).WithGuideline().Only(ctx)
	if err != nil {
		return err
	}
	g := revision.Edges.Guideline
	for {
		chunks, err := p.DB.GuidelineChunk.Query().
			Where(guidelinechunk.RevisionIDEQ(revisionID), p.notEmbedded()).
			Order(ent.Asc(guidelinechunk.FieldPosition)).
			Limit(chunksPerRequest).
			Select(guidelinechunk.FieldID, guidelinechunk.FieldHeading, guidelinechunk.FieldContent).
			All(ctx)
		if err != nil || len(chunks) == 0 {
			return err
		}
		texts := toDTOs(chunks, func(c *ent.GuidelineChunk) string {
			return fmt.Sprintf("title: %s (%s) > %s | text: %s", g.Title, g.DocumentNumber, c.Heading, c.Content)
		})
		vectors, err := p.Embedder.embed(ctx, texts...)
		if err != nil {
			return err
		}
		for i, chunk := range chunks {
			if err := p.DB.GuidelineChunk.UpdateOneID(chunk.ID).
				SetEmbedding(vectors[i]).SetEmbeddingModel(p.Embedder.Model).Exec(ctx); err != nil {
				return err
			}
		}
	}
}

func (p *Publisher) notEmbedded() predicate.GuidelineChunk {
	return guidelinechunk.Or(guidelinechunk.EmbeddingModelIsNil(), guidelinechunk.EmbeddingModelNEQ(p.Embedder.Model))
}

func (p *Publisher) swapIn(ctx context.Context, id int64) error {
	err := db.WithTx(ctx, p.DB, func(tx *ent.Tx) error {
		revision, err := lockRevision(ctx, tx, id)
		if err != nil || revision.PublishRequestedAt == nil {
			return err // The other server was faster.
		}
		if err := tx.GuidelineRevision.Update().
			Where(guidelinerevision.GuidelineIDEQ(revision.GuidelineID), guidelinerevision.StatusEQ(guidelinerevision.StatusPublished)).
			SetStatus(guidelinerevision.StatusArchived).
			Exec(ctx); err != nil {
			return err
		}
		if err := revision.Update().
			SetStatus(guidelinerevision.StatusPublished).
			SetPublishedAt(time.Now()).
			ClearPublishRequestedAt().
			Exec(ctx); err != nil {
			return err
		}
		entry := audit.By(0, "guideline.published")
		entry.AccountID = revision.PublishedBy // Nobody, once the account that asked is deleted.
		return entry.On("guideline_revision", id).Record(ctx, tx.Client())
	})
	if err == nil && p.OnChange != nil {
		p.OnChange(ctx)
	}
	return err
}
