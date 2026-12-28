// Package rest is what the clinic's slices share to answer requests: routes, refusals, optional fields and pages.
package rest

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rbac"
)

// Refusal is a 409 whose code tells the client why, so it can show the right message.
type Refusal struct {
	huma.ErrorModel
	Code    string `json:"code" doc:"Why, such as wrong_state or setting_missing"`
	Setting string `json:"setting,omitempty" doc:"The setting nobody has saved yet, for setting_missing"`
}

func Refuse(code, message string) error {
	return &Refusal{ErrorModel: huma.ErrorModel{Title: "Conflict", Status: http.StatusConflict, Detail: message}, Code: code}
}

func SettingMissing(key string) error {
	err := Refuse("setting_missing", "Phòng khám chưa thiết lập thông số cần thiết cho thao tác này.").(*Refusal)
	err.Setting = key
	return err
}

// Invalid is a 422 about one field of the body.
func Invalid(field, message string) error {
	return huma.Error422UnprocessableEntity("validation failed", &huma.ErrorDetail{Location: "body." + field, Message: message})
}

// NotConnected is a 503: another part of the system that this needs isn't built yet.
func NotConnected(what string) error {
	return huma.Error503ServiceUnavailable("Tính năng chưa sẵn sàng: " + what + ".")
}

type Body[T any] struct {
	Body T
}

func OK[T any](body T) (*Body[T], error) { return &Body[T]{body}, nil }

type ID struct {
	ID uuid.UUID `path:"id"`
}

// Add registers a route for signed-in accounts. The handler decides who may use it.
func Add[I, O any](
	grp *huma.Group, tag, id, method, path, summary string, status int,
	handler func(ctx context.Context, acc *ent.Account, in *I) (*O, error),
) {
	op := huma.Operation{
		OperationID: id, Method: method, Path: path, Summary: summary, Tags: []string{tag}, DefaultStatus: status,
		Errors: []int{http.StatusForbidden},
	}
	if strings.Contains(path, "{") {
		op.Errors = append(op.Errors, http.StatusNotFound)
	}
	if method != http.MethodGet {
		schema := grp.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[Refusal](), true, "Refusal")
		op.Responses = map[string]*huma.Response{"409": {
			Description: "Refused: `code` says why",
			Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schema}},
		}}
	}
	huma.Register(grp, op, func(ctx context.Context, in *I) (*O, error) {
		p, _ := authn.FromContext(ctx)
		out, err := handler(ctx, p.Account, in)
		if err != nil {
			return nil, httpError(ctx, id, err)
		}
		return out, nil
	})
}

func httpError(ctx context.Context, operation string, err error) error {
	var status huma.StatusError
	switch {
	case errors.As(err, &status):
		return status
	case ent.IsNotFound(err):
		return huma.Error404NotFound("Không tìm thấy.")
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("Bạn không có quyền thực hiện thao tác này.")
	default:
		slog.ErrorContext(ctx, "request failed", "operation", operation, "err", err)
		return huma.Error500InternalServerError("Đã xảy ra lỗi.")
	}
}

// Optional tells a field that was left out from one that was sent as null.
type Optional[T any] struct {
	Sent  bool
	Value *T
}

func (o *Optional[T]) UnmarshalJSON(data []byte) error {
	o.Sent = true
	return json.Unmarshal(data, &o.Value)
}

func (Optional[T]) Schema(r huma.Registry) *huma.Schema {
	schema := *huma.SchemaFromType(r, reflect.TypeFor[T]())
	schema.Nullable = true
	return &schema
}

// Page asks for one page of a list. IDs sort by creation, so the last ID of a page is where the next one starts.
type Page struct {
	Limit  int    `query:"limit" minimum:"1" maximum:"100" default:"20"`
	Cursor string `query:"cursor" format:"uuid" doc:"The next_cursor of the page before"`
}

func (p Page) After() (uuid.UUID, bool) {
	id, err := uuid.Parse(p.Cursor)
	return id, err == nil
}

// Take cuts the extra row that was read to see whether there is another page.
func Take[T any](p Page, rows []T, id func(T) uuid.UUID) ([]T, *string) {
	if len(rows) <= p.Limit {
		return rows, nil
	}
	next := id(rows[p.Limit-1]).String()
	return rows[:p.Limit], &next
}
