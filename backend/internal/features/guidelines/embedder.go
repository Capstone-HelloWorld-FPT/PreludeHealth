package guidelines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/pgvector/pgvector-go"

	"preludehealth/backend/internal/platform/config"
)

// embeddingSize is what guideline_chunks.embedding holds.
const embeddingSize = 1024

var embeddingHTTPClient = &http.Client{Timeout: 2 * time.Minute}

// Embedder turns passages and questions into vectors that are close when they are about the same thing. Anthropic has no
// embedding model, so this calls the gateway's `/v1/embeddings`. Questions may describe a patient, so its errors never
// hold what was sent or received.
type Embedder struct {
	APIKey  string
	BaseURL string
	Model   string
}

func (e *Embedder) embed(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	if e == nil {
		return nil, errors.New("guidelines: the embedding model is not configured")
	}
	payload, err := json.Marshal(map[string]any{"model": e.Model, "input": texts, "dimensions": embeddingSize})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(e.BaseURL, "/")+"/v1/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	slog.InfoContext(ctx, "calling an AI model", "provider", config.ProviderOf(e.Model), "model", e.Model)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+e.APIKey)
	resp, err := embeddingHTTPClient.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("guidelines: the embedding model could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("guidelines: the embedding model answered %d", resp.StatusCode)
	}

	var reply struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, errors.New("guidelines: the embedding model returned an unreadable reply")
	}
	if len(reply.Data) != len(texts) {
		return nil, fmt.Errorf("guidelines: %s returned %d vectors for %d texts", e.Model, len(reply.Data), len(texts))
	}
	vectors := make([]pgvector.Vector, len(texts))
	for _, item := range reply.Data {
		if item.Index < 0 || item.Index >= len(texts) || len(item.Embedding) != embeddingSize {
			return nil, fmt.Errorf("guidelines: %s returned vectors that don't fit", e.Model)
		}
		vectors[item.Index] = pgvector.NewVector(item.Embedding)
	}
	return vectors, nil
}
