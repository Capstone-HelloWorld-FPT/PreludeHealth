package assistant

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestToEinoMessages(t *testing.T) {
	msgs := ToEinoMessages("You are a helper.", []UIMessage{
		{Role: "user", Parts: []UIMsgPart{{Type: "text", Text: "Hello "}, {Type: "text", Text: "doctor"}}},
		{Role: "assistant", Content: "Hi there!"},
	})
	if len(msgs) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(msgs))
	}
	if msgs[0].Role != schema.System || msgs[1].Content != "Hello doctor" || msgs[2].Role != schema.Assistant {
		t.Fatalf("unexpected converted messages: %+v", msgs)
	}
}

func TestStreamToAISDKProtocol(t *testing.T) {
	sr, sw := schema.Pipe[*schema.Message](4)
	go func() {
		defer sw.Close()
		sw.Send(&schema.Message{Role: schema.Assistant, ReasoningContent: "thinking..."}, nil)
		sw.Send(&schema.Message{Role: schema.Assistant, Content: "Hello "}, nil)
		sw.Send(&schema.Message{Role: schema.Assistant, Content: "Prelude!"}, nil)
	}()

	rec := httptest.NewRecorder()
	if err := StreamToAISDK(context.Background(), rec, sr); err != nil {
		t.Fatalf("StreamToAISDK: %v", err)
	}

	if got := rec.Header().Get("x-vercel-ai-ui-message-stream"); got != "v1" {
		t.Fatalf("expected header x-vercel-ai-ui-message-stream=v1, got %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		`"type":"start"`,
		`"type":"start-step"`,
		`"type":"reasoning-start"`,
		`"delta":"thinking..."`,
		`"type":"reasoning-end"`,
		`"type":"text-start"`,
		`"delta":"Hello "`,
		`"delta":"Prelude!"`,
		`"type":"text-end"`,
		`"type":"finish-step"`,
		`"type":"finish"`,
		"data: [DONE]",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("SSE output missing %q\nfull body:\n%s", want, body)
		}
	}
}
