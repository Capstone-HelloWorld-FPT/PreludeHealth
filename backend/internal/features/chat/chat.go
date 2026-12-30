// Package chat answers health workers from the published guidelines. It searches them with a tool, cites what it found,
// and keeps nothing: questions may describe a patient, so they are never stored or logged.
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	aisdk "github.com/grafana/ai-sdk"
	"github.com/grafana/ai-sdk/provider"

	"preludehealth/backend/internal/features/guidelines"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/config"
	"preludehealth/backend/internal/platform/ratelimit"
	"preludehealth/backend/internal/platform/rbac"
)

const (
	// The page sends at most 30 messages, and every token is paid for.
	maxBytes     = 300_000
	maxMessages  = 50
	maxPerMinute = 10
	// maxOutputTokens covers one step, with the model's thinking.
	maxOutputTokens = 16_000
	// maxSteps only stops a run that goes in circles.
	maxSteps = 10
)

type Feature struct {
	Clinic   *care.Clinic
	Checker  *rbac.Checker
	Limiter  *ratelimit.Limiter
	Searcher *guidelines.Searcher
	// Model must be able to call tools. Nil turns the chat off.
	Model provider.LanguageModel
}

// Register adds the chat, which `useChat` of the AI SDK for React reads.
func (f *Feature) Register(mux *http.ServeMux, authenticator *authn.Authenticator) {
	mux.HandleFunc("POST /api/chat-messages", authenticator.Handler(f.answer))
}

func (f *Feature) answer(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	p, _ := authn.FromContext(ctx)
	if err := f.Checker.RequireAny(ctx, p.Account, rbac.GuidelinesAsk); errors.Is(err, rbac.ErrForbidden) {
		authn.WriteProblem(w, http.StatusForbidden, "Bạn không có quyền đặt câu hỏi cho trợ lý.")
		return
	} else if err != nil {
		slog.ErrorContext(ctx, "chat permission check failed", "err", err)
		authn.WriteProblem(w, http.StatusInternalServerError, "Đã xảy ra lỗi. Hãy thử lại.")
		return
	}
	if f.Model == nil {
		authn.WriteProblem(w, http.StatusServiceUnavailable, "Trợ lý chưa được thiết lập.")
		return
	}
	if !f.Limiter.Allow("chat:"+strconv.FormatInt(p.Account.ID, 10), maxPerMinute, time.Minute) {
		authn.WriteProblem(w, http.StatusTooManyRequests, "Bạn đặt quá nhiều câu hỏi. Chờ một phút rồi thử lại.")
		return
	}
	var body struct {
		Messages []aisdk.UIMessage `json:"messages"`
		As       care.Audience     `json:"as"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(&body); err != nil {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Không đọc được cuộc trò chuyện hoặc nội dung quá dài.")
		return
	}
	asker, err := f.Clinic.AskerOf(ctx, p.Account, body.As)
	if err != nil {
		slog.ErrorContext(ctx, "who is asking the assistant could not be told", "err", err)
		authn.WriteProblem(w, http.StatusInternalServerError, "Đã xảy ra lỗi. Hãy thử lại.")
		return
	}
	if !f.Clinic.MayAskGenerally(ctx, asker) {
		authn.WriteProblem(w, http.StatusForbidden, "Bạn chưa đồng ý dùng hỏi đáp AI. Hãy bật ở phần đồng ý dữ liệu.")
		return
	}
	conversation, ok := conversationOf(body.Messages)
	if !ok {
		authn.WriteProblem(w, http.StatusUnprocessableEntity, "Tin nhắn cuối phải là một câu hỏi.")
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

	slog.InfoContext(ctx, "calling an AI model",
		"provider", config.ProviderOf(f.Model.ModelID()), "model", f.Model.ModelID())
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
		aisdk.OnUIMessageStreamError(func(error) string {
			return "Trợ lý không thể hoàn thành câu trả lời này. Hãy thử lại."
		}),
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
