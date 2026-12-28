package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// UIMessage matches the message payload sent by Vercel AI SDK (@ai-sdk/react useChat v5/v6).
type UIMessage struct {
	ID      string      `json:"id,omitempty"`
	Role    string      `json:"role"`
	Content string      `json:"content,omitempty"`
	Parts   []UIMsgPart `json:"parts,omitempty"`
}

type UIMsgPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

type ChatRequest struct {
	ID       string      `json:"id,omitempty"`
	Messages []UIMessage `json:"messages"`
}

func ToEinoMessages(systemPrompt string, msgs []UIMessage) []*schema.Message {
	out := make([]*schema.Message, 0, len(msgs)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		out = append(out, schema.SystemMessage(systemPrompt))
	}
	for _, m := range msgs {
		text := m.Content
		if text == "" && len(m.Parts) > 0 {
			var sb strings.Builder
			for _, p := range m.Parts {
				if p.Type == "text" && p.Text != "" {
					sb.WriteString(p.Text)
				}
			}
			text = sb.String()
		}
		switch strings.ToLower(m.Role) {
		case "system":
			out = append(out, schema.SystemMessage(text))
		case "assistant":
			out = append(out, schema.AssistantMessage(text, nil))
		default:
			out = append(out, schema.UserMessage(text))
		}
	}
	return out
}

// StreamToAISDK translates an Eino StreamReader into Vercel AI SDK UI Message Stream Protocol v1 (SSE).
func StreamToAISDK(ctx context.Context, w http.ResponseWriter, stream *schema.StreamReader[*schema.Message]) error {
	defer stream.Close()

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("x-vercel-ai-ui-message-stream", "v1")
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)
	writeEvent := func(payload any) error {
		data, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		if flusher != nil {
			flusher.Flush()
		}
		return nil
	}

	msgID := "msg_" + uuid.NewString()
	textID := "txt_" + uuid.NewString()
	reasoningID := "rsn_" + uuid.NewString()

	if err := writeEvent(map[string]any{"type": "start", "messageId": msgID}); err != nil {
		return err
	}
	if err := writeEvent(map[string]any{"type": "start-step"}); err != nil {
		return err
	}

	textStarted := false
	reasoningStarted := false

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		chunk, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// The provider's message may hold details that aren't for the browser.
			slog.ErrorContext(ctx, "assistant stream failed", "err", err)
			_ = writeEvent(map[string]any{"type": "error", "errorText": "AI generation failed."})
			break
		}
		if chunk == nil {
			continue
		}

		if chunk.ReasoningContent != "" {
			if !reasoningStarted {
				if err := writeEvent(map[string]any{"type": "reasoning-start", "id": reasoningID}); err != nil {
					return err
				}
				reasoningStarted = true
			}
			if err := writeEvent(map[string]any{"type": "reasoning-delta", "id": reasoningID, "delta": chunk.ReasoningContent}); err != nil {
				return err
			}
		}

		if chunk.Content != "" {
			if reasoningStarted {
				if err := writeEvent(map[string]any{"type": "reasoning-end", "id": reasoningID}); err != nil {
					return err
				}
				reasoningStarted = false
			}
			if !textStarted {
				if err := writeEvent(map[string]any{"type": "text-start", "id": textID}); err != nil {
					return err
				}
				textStarted = true
			}
			if err := writeEvent(map[string]any{"type": "text-delta", "id": textID, "delta": chunk.Content}); err != nil {
				return err
			}
		}
	}

	if reasoningStarted {
		_ = writeEvent(map[string]any{"type": "reasoning-end", "id": reasoningID})
	}
	if textStarted {
		_ = writeEvent(map[string]any{"type": "text-end", "id": textID})
	}
	_ = writeEvent(map[string]any{"type": "finish-step"})
	_ = writeEvent(map[string]any{"type": "finish"})
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	if flusher != nil {
		flusher.Flush()
	}
	return nil
}
