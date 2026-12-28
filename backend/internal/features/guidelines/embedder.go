package guidelines

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pgvector/pgvector-go"
)

// embeddingSize is what guideline_chunks.embedding holds.
const embeddingSize = 1024

var embeddingHTTPClient = &http.Client{Timeout: 2 * time.Minute}

// Embedder turns passages and questions into vectors that are close when they are about the same thing. Questions may
// describe a patient, so its errors never hold what was sent or received.
type Embedder struct {
	apiKey   string
	endpoint string
	model    string
	http     *http.Client
}

func NewEmbedder(_ context.Context, apiKey, baseURL, model string) (*Embedder, error) {
	return &Embedder{
		apiKey:   apiKey,
		endpoint: strings.TrimRight(baseURL, "/") + "/embeddings",
		model:    model,
		http:     embeddingHTTPClient,
	}, nil
}

func (e *Embedder) embed(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	if e == nil {
		return nil, errors.New("guidelines: the embedding model is not configured")
	}
	payload, err := json.Marshal(struct {
		Model      string   `json:"model"`
		Input      []string `json:"input"`
		Dimensions int      `json:"dimensions"`
	}{
		Model:      e.model,
		Input:      texts,
		Dimensions: embeddingSize,
	})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if e.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+e.apiKey)
	}

	resp, err := e.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("guidelines: the embedding model could not be reached or refused the request")
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, errors.New("guidelines: the embedding model could not be reached or refused the request")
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
		return nil, fmt.Errorf("guidelines: %s returned %d vectors for %d texts", e.model, len(reply.Data), len(texts))
	}

	vectors := make([]pgvector.Vector, len(texts))
	seen := make([]bool, len(texts))
	for _, item := range reply.Data {
		if item.Index < 0 || item.Index >= len(texts) || seen[item.Index] {
			return nil, fmt.Errorf("guidelines: %s returned an invalid vector index %d", e.model, item.Index)
		}
		if len(item.Embedding) != embeddingSize {
			return nil, fmt.Errorf("guidelines: %s returned %d numbers instead of %d", e.model, len(item.Embedding), embeddingSize)
		}
		seen[item.Index] = true
		vectors[item.Index] = pgvector.NewVector(item.Embedding)
	}
	return vectors, nil
}
