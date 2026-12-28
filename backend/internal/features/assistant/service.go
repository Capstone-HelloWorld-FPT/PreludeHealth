package assistant

import (
	"context"
	"errors"
	"fmt"

	"github.com/cloudwego/eino-ext/components/model/openai"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

var ErrNotConfigured = errors.New("assistant: OPENAI_API_KEY is not configured")

type Config struct {
	APIKey  string
	Model   string
	BaseURL string
}

type Service struct {
	chatModel model.ToolCallingChatModel
}

func NewService(ctx context.Context, cfg Config) (*Service, error) {
	if cfg.APIKey == "" {
		return nil, nil
	}
	modelName := cfg.Model
	if modelName == "" {
		modelName = "gpt-4o-mini"
	}
	cm, err := openai.NewChatModel(ctx, &openai.ChatModelConfig{
		APIKey:  cfg.APIKey,
		Model:   modelName,
		BaseURL: cfg.BaseURL,
	})
	if err != nil {
		return nil, fmt.Errorf("assistant: init openai chat model: %w", err)
	}
	return &Service{chatModel: cm}, nil
}

func (s *Service) Generate(ctx context.Context, messages []*schema.Message) (*schema.Message, error) {
	if s == nil || s.chatModel == nil {
		return nil, ErrNotConfigured
	}
	return s.chatModel.Generate(ctx, messages)
}

func (s *Service) Stream(ctx context.Context, messages []*schema.Message) (*schema.StreamReader[*schema.Message], error) {
	if s == nil || s.chatModel == nil {
		return nil, ErrNotConfigured
	}
	return s.chatModel.Stream(ctx, messages)
}
