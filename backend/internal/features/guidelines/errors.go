package guidelines

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/rbac"
)

// invalid reports a mistake on one field of the request.
func invalid(field, message string) error {
	return huma.Error422UnprocessableEntity(message, &huma.ErrorDetail{Location: "body." + field, Message: message})
}

// httpError maps whatever a step returned onto an HTTP error, and logs what the person can do nothing about.
func httpError(ctx context.Context, err error) huma.StatusError {
	if status, ok := errors.AsType[huma.StatusError](err); ok {
		return status
	}
	switch {
	case errors.Is(err, rbac.ErrForbidden):
		return huma.Error403Forbidden("You do not have permission to do this with guidelines.")
	case ent.IsNotFound(err):
		return huma.Error404NotFound("Guideline not found.")
	default:
		slog.ErrorContext(ctx, "guideline request failed", "err", err)
		return huma.Error500InternalServerError("Something went wrong. Please try again.")
	}
}

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status := httpError(r.Context(), err)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status.GetStatus())
	_ = json.NewEncoder(w).Encode(status)
}
