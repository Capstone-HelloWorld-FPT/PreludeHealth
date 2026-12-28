package documents

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/go-co-op/gocron/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/document"
	"preludehealth/backend/ent/documentpage"
	"preludehealth/backend/internal/platform/storage"
)

const (
	sendPeriod    = 3 * time.Second
	collectPeriod = 30 * time.Second
)

// Processor has requested PDFs read in the background: it sends their pages to the model in batches, then collects the
// batches as they end. What it waits for is in the database, so it goes on after a restart. Two servers may run one
// during a deployment: sending twice gives the same batches, and saving a page twice changes nothing.
type Processor struct {
	DB     *ent.Client
	Files  *storage.S3
	Reader *BatchReader
}

// Schedule adds the processor's two jobs. They can run side by side: one only touches PDFs without batches, the other
// only those with.
func (p *Processor) Schedule(scheduler gocron.Scheduler) error {
	if _, err := scheduler.NewJob(gocron.DurationJob(sendPeriod), gocron.NewTask(p.Send), gocron.WithName("documents.send")); err != nil {
		return err
	}
	_, err := scheduler.NewJob(gocron.DurationJob(collectPeriod), gocron.NewTask(p.Collect), gocron.WithName("documents.collect"))
	return err
}

// Send sends the missing pages of every PDF that was just requested.
func (p *Processor) Send(ctx context.Context) error {
	requested, err := p.processing(ctx)
	if err != nil {
		return err
	}
	for _, d := range requested {
		if len(d.BatchIds) > 0 {
			continue
		}
		ids, err := p.send(ctx, d)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			slog.ErrorContext(ctx, "document could not be sent", "document_id", d.ID, "err", err)
		}
		if len(ids) == 0 {
			err = p.finish(ctx, d)
		} else {
			// Whatever was accepted is paid for, so it is worth waiting for even if the rest failed.
			err = d.Update().SetBatchIds(ids).Exec(ctx)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Collect saves the pages of every batch that has ended.
func (p *Processor) Collect(ctx context.Context) error {
	sent, err := p.processing(ctx)
	if err != nil {
		return err
	}
	for _, d := range sent {
		if len(d.BatchIds) == 0 {
			continue
		}
		var running []string
		for _, id := range d.BatchIds {
			pages, over, err := p.Reader.collect(ctx, id)
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				slog.ErrorContext(ctx, "batch could not be collected", "document_id", d.ID, "batch_id", id, "err", err)
			}
			if !over {
				running = append(running, id)
				continue
			}
			for page, markdown := range pages {
				if page < 1 || page > d.PageCount {
					continue
				}
				if err := p.DB.DocumentPage.Create().SetDocumentID(d.ID).SetPage(page).SetMarkdown(markdown).
					OnConflictColumns(documentpage.FieldDocumentID, documentpage.FieldPage).Ignore().Exec(ctx); err != nil {
					return err
				}
			}
		}
		if len(running) == 0 {
			err = p.finish(ctx, d)
		} else if len(running) < len(d.BatchIds) {
			err = d.Update().SetBatchIds(running).Exec(ctx)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *Processor) processing(ctx context.Context) ([]*ent.Document, error) {
	return p.DB.Document.Query().
		Where(document.StatusEQ(document.StatusProcessing)).Order(ent.Asc(document.FieldUpdatedAt)).All(ctx)
}

// finish settles a PDF that nothing is running for any more.
func (p *Processor) finish(ctx context.Context, d *ent.Document) error {
	from, to := requestedPages(d)
	read, err := d.QueryPages().Where(documentpage.PageGTE(from), documentpage.PageLTE(to)).Count(ctx)
	if err != nil {
		return err
	}
	update := d.Update().ClearBatchIds().SetStatus(document.StatusReady)
	if read < to-from+1 {
		update.SetStatus(document.StatusFailed).
			SetError("Không đọc được một số trang. Hãy thử lại để tiếp tục với các trang còn thiếu.")
	}
	return update.Exec(ctx)
}

// requestedPages is the whole PDF if it was requested before a range could be chosen.
func requestedPages(d *ent.Document) (from, to int) {
	if d.FromPage == nil || d.ToPage == nil {
		return 1, d.PageCount
	}
	return *d.FromPage, *d.ToPage
}

// send returns the batches that were accepted, also when it fails.
func (p *Processor) send(ctx context.Context, d *ent.Document) ([]string, error) {
	var read []int
	if err := d.QueryPages().Select(documentpage.FieldPage).Scan(ctx, &read); err != nil {
		return nil, err
	}
	done := make(map[int]bool, len(read))
	for _, page := range read {
		done[page] = true
	}

	file, _, err := p.Files.Open(ctx, fileKey(d.Sha256))
	if err != nil {
		return nil, err
	}
	content, err := io.ReadAll(file)
	_ = file.Close()
	if err != nil {
		return nil, err
	}
	pdf, err := openPDF(ctx, bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return nil, err
	}
	defer pdf.close()

	from, to := requestedPages(d)
	var ids []string
	var requests []anthropic.MessageBatchNewParamsRequest
	size := 0
	flush := func() error {
		if len(requests) == 0 {
			return nil
		}
		// The document only changes once its batches are saved. If the server stops before that, the same batches come back.
		key := fmt.Sprintf("document-%d-%d-%s", d.ID, d.UpdatedAt.UnixMicro(), requests[0].CustomID)
		id, err := p.Reader.send(ctx, key, requests)
		if err != nil {
			return err
		}
		ids, requests, size = append(ids, id), nil, 0
		return nil
	}
	for page := from; page <= to; page++ {
		if done[page] {
			continue
		}
		png, err := pdf.render(page)
		if err != nil {
			return ids, err
		}
		// Base64 takes a third more, and the prompt a little.
		added := len(png)*4/3 + 4096
		if size+added > maxBatchBytes {
			if err := flush(); err != nil {
				return ids, err
			}
		}
		requests, size = append(requests, p.Reader.request(page, png)), size+added
	}
	return ids, flush()
}
