package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/internal/platform/auth"
)

const systemPrompt = "You are PreludeHealth's rehabilitation assistant. Provide cautious guidance and always advise emergency care (113) for acute stroke warning signs."

const maxChatBytes = 1 << 20

type CompleteInput struct {
	Body ChatRequest
}

type CompleteResponse struct {
	Body struct {
		Content string `json:"content"`
	}
}

func Register(grp *huma.Group, mux *http.ServeMux, svc *Service, authenticator *auth.Authenticator) {
	huma.Register(grp, huma.Operation{
		OperationID: "assistant-complete",
		Method:      http.MethodPost,
		Path:        "/assistant/complete",
		Summary:     "Generate a non-streaming AI assistant completion via Eino",
		Tags:        []string{"Assistant"},
	}, func(ctx context.Context, in *CompleteInput) (*CompleteResponse, error) {
		if len(in.Body.Messages) == 0 {
			return nil, huma.Error422UnprocessableEntity("At least one message is required.")
		}
		msg, err := svc.Generate(ctx, ToEinoMessages(systemPrompt, in.Body.Messages))
		if errors.Is(err, ErrNotConfigured) {
			return nil, huma.Error503ServiceUnavailable("AI assistant is not configured.")
		}
		if err != nil {
			return nil, huma.Error502BadGateway("AI generation failed.")
		}
		resp := &CompleteResponse{}
		resp.Body.Content = msg.Content
		return resp, nil
	})

	// Streaming SSE endpoint compatible with @ai-sdk/react `useChat({ api: '/api/assistant/chat' })`.
	mux.HandleFunc("POST /api/assistant/chat", authenticator.Handler(func(w http.ResponseWriter, r *http.Request) {
		var req ChatRequest
		body := http.MaxBytesReader(w, r.Body, maxChatBytes)
		if err := json.NewDecoder(body).Decode(&req); err != nil || len(req.Messages) == 0 {
			auth.WriteProblem(w, http.StatusUnprocessableEntity, "Valid messages array is required.")
			return
		}

		stream, err := svc.Stream(r.Context(), ToEinoMessages(systemPrompt, req.Messages))
		if errors.Is(err, ErrNotConfigured) {
			auth.WriteProblem(w, http.StatusServiceUnavailable, "AI assistant is not configured.")
			return
		}
		if err != nil {
			slog.ErrorContext(r.Context(), "assistant stream failed to start", "err", err)
			auth.WriteProblem(w, http.StatusBadGateway, "Failed to start AI stream.")
			return
		}
		_ = StreamToAISDK(r.Context(), w, stream)
	}))
}
