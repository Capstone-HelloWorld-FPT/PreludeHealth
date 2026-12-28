package guidelines

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cloudwego/eino-ext/components/embedding/openai"
	"github.com/cloudwego/eino/components/embedding"
	"github.com/pgvector/pgvector-go"
)

// embeddingSize is what guideline_chunks.embedding holds.
const embeddingSize = 1024

// Embedder turns passages and questions into vectors that are close when they are about the same thing. Questions may
// describe a patient, so its errors never hold what was sent or received.
type Embedder struct {
	model  string
	client embedding.Embedder
}

func NewEmbedder(ctx context.Context, apiKey, baseURL, model string) (*Embedder, error) {
	size := embeddingSize
	client, err := openai.NewEmbedder(ctx, &openai.EmbeddingConfig{
		APIKey: apiKey, BaseURL: baseURL, Model: model, Dimensions: &size, Timeout: 2 * time.Minute,
	})
	if err != nil {
		return nil, fmt.Errorf("guidelines: init embedding model: %w", err)
	}
	return &Embedder{model: model, client: client}, nil
}

func (e *Embedder) embed(ctx context.Context, texts ...string) ([]pgvector.Vector, error) {
	replies, err := e.client.EmbedStrings(ctx, texts)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("guidelines: the embedding model could not be reached or refused the request")
	}
	if len(replies) != len(texts) {
		return nil, fmt.Errorf("guidelines: %s returned %d vectors for %d texts", e.model, len(replies), len(texts))
	}
	vectors := make([]pgvector.Vector, len(replies))
	for i, reply := range replies {
		if len(reply) != embeddingSize {
			return nil, fmt.Errorf("guidelines: %s returned %d numbers instead of %d", e.model, len(reply), embeddingSize)
		}
		numbers := make([]float32, embeddingSize)
		for j, number := range reply {
			numbers[j] = float32(number)
		}
		vectors[i] = pgvector.NewVector(numbers)
	}
	return vectors, nil
}
