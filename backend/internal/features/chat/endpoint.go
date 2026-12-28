// Package chat answers health workers from the published guidelines. It searches them with a tool, cites what it found,
// and keeps nothing: questions may describe a patient, so they are never stored or logged.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	aisdk "github.com/grafana/ai-sdk"
	"github.com/grafana/ai-sdk/provider"

	"preludehealth/backend/internal/features/guidelines"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/rbac"
)

const (
	// The page sends at most 30 messages, and every token is paid for.
	maxBytes        = 300_000
	maxMessages     = 50
	maxPerMinute    = 10
	maxOutputTokens = 8000
	// maxSteps only stops a run that goes in circles.
	maxSteps = 10
)

type Feature struct {
	Checker  *rbac.Checker
	Limiter  *pauth.RateLimiter
	Searcher *guidelines.Searcher
	// Model must be able to call tools. Nil turns the chat off.
	Model provider.LanguageModel
}

// Register adds the chat, which `useChat` of the AI SDK for React reads.
func (f *Feature) Register(mux *http.ServeMux, authenticator *pauth.Authenticator) {
	mux.HandleFunc("POST /api/chat-messages", authenticator.Handler(f.answer))
}

func (f *Feature) answer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := pauth.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.GuidelinesAsk); errors.Is(err, rbac.ErrForbidden) {
		pauth.WriteProblem(w, http.StatusForbidden, "You do not have permission to ask the assistant.")
		return
	} else if err != nil {
		slog.ErrorContext(ctx, "chat permission check failed", "err", err)
		pauth.WriteProblem(w, http.StatusInternalServerError, "Something went wrong. Please try again.")
		return
	}
	if f.Model == nil {
		pauth.WriteProblem(w, http.StatusServiceUnavailable, "The assistant isn't set up yet.")
		return
	}
	if !f.Limiter.Allow("chat:"+strconv.FormatInt(p.Account.ID, 10), maxPerMinute, time.Minute) {
		pauth.WriteProblem(w, http.StatusTooManyRequests, "Too many questions. Wait a minute and try again.")
		return
	}
	var body struct {
		Messages []aisdk.UIMessage `json:"messages"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(&body); err != nil {
		pauth.WriteProblem(w, http.StatusUnprocessableEntity, "The chat could not be read, or is too long.")
		return
	}
	conversation, ok := conversationOf(body.Messages)
	if !ok {
		pauth.WriteProblem(w, http.StatusUnprocessableEntity, "The last message must be a question.")
		return
	}
	if err := f.stream(ctx, w, conversation); err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "chat reply could not be sent", "err", err)
	}
}

func (f *Feature) stream(ctx context.Context, w http.ResponseWriter, conversation []provider.Message) error {
	search, err := aisdk.TypedTool(aisdk.TypedToolDef[searchInput, []guidelines.Passage]{
		Name: "searchGuidelines",
		Description: "Tìm các đoạn trích trong hướng dẫn phục hồi chức năng của Bộ Y tế đang có hiệu lực, theo nghĩa và " +
			"theo từ khóa. Mỗi lần trả về vài đoạn liên quan nhất, kèm văn bản và số trang; đoạn xếp sau có thể không " +
			"liên quan. Câu hỏi có nhiều ý thì tìm riêng từng ý sẽ chính xác hơn.",
		Execute: func(ctx context.Context, in searchInput, _ aisdk.ToolExecutionOptions) ([]guidelines.Passage, error) {
			passages, err := f.Searcher.Search(ctx, in.Query)
			if err != nil {
				if ctx.Err() == nil {
					slog.WarnContext(ctx, "guideline search failed", "err", err)
				}
				return nil, errors.New("Không tìm kiếm được lúc này.")
			}
			return passages, nil
		},
	})
	if err != nil {
		return err
	}

	result := aisdk.StreamText(ctx, f.Model,
		aisdk.WithSystem(instructions+"\n<current_date>"+guidelines.Today().Format("02/01/2006")+"</current_date>"),
		aisdk.WithModelMessages(conversation...),
		aisdk.WithTools(aisdk.ToolSet{"searchGuidelines": search}),
		aisdk.WithMaxOutputTokens(maxOutputTokens),
		aisdk.WithTimeout(aisdk.TimeoutConfig{Total: 5 * time.Minute, FirstChunk: time.Minute, Chunk: time.Minute}),
		aisdk.WithStopWhen(aisdk.StepCountIs(maxSteps)),
		aisdk.WithPrepareStep(func(step aisdk.PrepareStepState) (*aisdk.PrepareStepResult, error) {
			if step.StepNumber < maxSteps-1 {
				return nil, nil
			}
			return &aisdk.PrepareStepResult{ToolChoice: &provider.ToolChoice{Type: provider.ToolChoiceNone}}, nil
		}),
		aisdk.OnError(func(err error) {
			if ctx.Err() != nil {
				return
			}
			// The error's message may quote the conversation.
			status := 0
			if call, ok := errors.AsType[*provider.APICallError](err); ok {
				status = call.StatusCode
			}
			slog.WarnContext(ctx, "the chat model failed", "status", status)
		}),
	)
	return aisdk.WriteUIMessageStream(w, result,
		aisdk.WithUIMessageStreamReasoning(false),
		aisdk.WithUIMessageStreamMessageMetadata(support()),
		aisdk.OnUIMessageStreamError(func(error) string { return "The assistant couldn't finish this reply. Try again." }),
	)
}

type searchInput struct {
	Query string `json:"query" jsonschema:"description=Điều cần tìm\\, bằng tiếng Việt và đủ nghĩa khi đứng một mình\\, ví dụ: chống chỉ định của điện xung"`
}

// conversationOf keeps only what was said. The browser could make up anything else, such as passages that no search
// found or instructions from the system. It returns false unless the last message is a question.
func conversationOf(messages []aisdk.UIMessage) ([]provider.Message, bool) {
	if len(messages) == 0 || len(messages) > maxMessages {
		return nil, false
	}
	var conversation []provider.Message
	for _, message := range messages {
		var said strings.Builder
		for _, part := range message.Parts {
			if text, ok := part.(aisdk.TextPart); ok {
				said.WriteString(text.Text)
			}
		}
		text := strings.TrimSpace(said.String())
		switch message.Role {
		case aisdk.RoleUser:
			if text != "" {
				conversation = append(conversation, provider.UserText(text))
			}
		case aisdk.RoleAssistant:
			// Its passages are gone, and a reply may only cite what it found itself. Models want a question first.
			if text = citation.ReplaceAllString(text, ""); text != "" && len(conversation) > 0 {
				conversation = append(conversation, provider.AssistantText(text))
			}
		default:
			return nil, false
		}
	}
	last := messages[len(messages)-1].Role
	ok := last == aisdk.RoleUser && len(conversation) > 0 && conversation[len(conversation)-1].Role == provider.RoleUser
	return conversation, ok
}

// citation matches `[k2f9c]`, `[k2f9c, k81b3]` and bare numbers: a model that makes up its own must not pass.
var citation = regexp.MustCompile(`\s*\[(?:k[0-9a-f]{4}|\d+)(?:\s*,\s*(?:k[0-9a-f]{4}|\d+))*\]`)

// support tells the page, once the reply is finished, whether it cites passages it found and only those.
func support() func(aisdk.TextStreamPart) json.RawMessage {
	var reply strings.Builder
	var found []string
	return func(part aisdk.TextStreamPart) json.RawMessage {
		switch part := part.(type) {
		case aisdk.StreamTextDelta:
			reply.WriteString(part.Text)
		case aisdk.StreamToolResult:
			var passages []guidelines.Passage
			if json.Unmarshal(part.Output, &passages) == nil {
				for _, passage := range passages {
					found = append(found, passage.ID)
				}
			}
		case aisdk.StreamFinish:
			return json.RawMessage(`{"supported":` + strconv.FormatBool(citesOnly(reply.String(), found)) + `}`)
		}
		return nil
	}
}

func citesOnly(reply string, found []string) bool {
	citations := citation.FindAllString(reply, -1)
	for _, cited := range citations {
		for id := range strings.SplitSeq(strings.Trim(strings.TrimSpace(cited), "[]"), ",") {
			if !slices.Contains(found, strings.TrimSpace(id)) {
				return false
			}
		}
	}
	return len(citations) > 0
}
