package api

import (
	"preludehealth/backend/internal/features/documents"
	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/platform/config"
)

func NewEmbedder(cfg config.Config) *guidelines.Embedder {
	if !cfg.MayCallAI(cfg.EmbeddingsModel) {
		return nil
	}
	return &guidelines.Embedder{APIKey: cfg.AIAPIKey, BaseURL: cfg.AIBaseURL, Model: cfg.EmbeddingsModel}
}

func NewPageReader(cfg config.Config) *documents.BatchReader {
	if !cfg.MayCallAI(cfg.OCRModel) {
		return nil
	}
	return documents.NewBatchReader(cfg.AIAPIKey, cfg.AIBaseURL, cfg.OCRModel)
}
