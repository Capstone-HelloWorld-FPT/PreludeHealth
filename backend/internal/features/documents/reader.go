package documents

import (
	"context"
	"encoding/base64"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"preludehealth/backend/internal/platform/config"
)

const (
	readerTimeout = 5 * time.Minute
	// maxPageTokens is several times a dense page. A reply that reaches it was cut short, or the model repeats itself.
	maxPageTokens = 12000
	// maxBatchBytes stays below the 20 MB that Vercel AI Gateway accepts: about 60 pages.
	maxBatchBytes = 15 << 20
)

const prompt = `Transcribe this page of a Vietnamese Ministry of Health guideline as Markdown, in reading order.
Copy exactly what is printed: never correct spelling, complete, translate or summarize. Keep every number, unit and symbol (≥ ≤ < > ± ° µ β) as printed. Write [?] for anything unreadable.
Separate blocks with one blank line: one block per heading, paragraph, list item, table or figure. Start headings with # to ######, by level. Write tables as HTML without styling, with rowspan and colspan only on merged cells. For a figure, write only the text printed in it, inside <figure></figure>. Put running headers, footers and the page number inside <footer></footer>.
Return only the Markdown, with no code fence.`

// BatchReader has Claude transcribe pages in batches, at half the price of asking for each page. A batch can take up to
// a day.
type BatchReader struct {
	claude anthropic.Client
	model  string
}

func NewBatchReader(apiKey, baseURL, model string) *BatchReader {
	// Only our own settings count, not the ANTHROPIC_* variables of whoever runs the server.
	claude := anthropic.NewClient(option.WithoutEnvironmentDefaults(), option.WithBaseURL(baseURL), option.WithAPIKey(apiKey))
	return &BatchReader{claude: claude, model: model}
}

func (r *BatchReader) request(page int, png []byte) anthropic.MessageBatchNewParamsRequest {
	// Thinking makes it dearer, and no better at copying.
	thinking := anthropic.NewThinkingConfigDisabledParam()
	return anthropic.MessageBatchNewParamsRequest{
		CustomID: "page-" + strconv.Itoa(page),
		Params: anthropic.MessageBatchNewParamsRequestParams{
			Model:     r.model,
			MaxTokens: maxPageTokens,
			Thinking:  anthropic.ThinkingConfigParamUnion{OfDisabled: &thinking},
			Messages: []anthropic.MessageParam{anthropic.NewUserMessage(
				// Claude reads best with the image before the text.
				anthropic.NewImageBlockBase64("image/png", base64.StdEncoding.EncodeToString(png)),
				anthropic.NewTextBlock(prompt),
			)},
		},
	}
}

// send starts a batch and returns its ID. Sending the same key again returns the first batch.
func (r *BatchReader) send(ctx context.Context, key string, requests []anthropic.MessageBatchNewParamsRequest) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, readerTimeout)
	defer cancel()
	slog.InfoContext(ctx, "calling an AI model", "provider", config.ProviderOf(r.model), "model", r.model)
	batch, err := r.claude.Messages.Batches.New(ctx, anthropic.MessageBatchNewParams{Requests: requests},
		option.WithHeader("Idempotency-Key", key))
	if err != nil {
		return "", err
	}
	if batch.ID == "" {
		return "", errors.New("documents: the new batch has no ID")
	}
	return batch.ID, nil
}

// collect returns the Markdown of every page that the batch could read, and whether there is nothing left to wait for:
// the batch ended, or no longer exists.
func (r *BatchReader) collect(ctx context.Context, id string) (pages map[int]string, over bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, readerTimeout)
	defer cancel()
	batch, err := r.claude.Messages.Batches.Get(ctx, id, anthropic.MessageBatchGetParams{})
	if err != nil {
		return nil, isGone(err), err
	}
	if batch.ProcessingStatus != anthropic.MessageBatchProcessingStatusEnded {
		return nil, false, nil
	}

	results := r.claude.Messages.Batches.ResultsStreaming(ctx, id, anthropic.MessageBatchResultsParams{})
	defer results.Close()
	pages = make(map[int]string)
	for results.Next() {
		line := results.Current()
		message := line.Result.Message
		page, err := strconv.Atoi(strings.TrimPrefix(line.CustomID, "page-"))
		// Anything but a complete reply leaves the page missing.
		if err != nil || line.Result.Type != "succeeded" || message.StopReason != anthropic.StopReasonEndTurn {
			continue
		}
		var text strings.Builder
		for _, block := range message.Content {
			text.WriteString(block.Text)
		}
		pages[page] = clean(text.String())
	}
	if err := results.Err(); err != nil {
		return nil, isGone(err), err
	}
	return pages, true, nil
}

func isGone(err error) bool {
	refused, ok := errors.AsType[*anthropic.Error](err)
	return ok && refused.StatusCode == http.StatusNotFound
}
