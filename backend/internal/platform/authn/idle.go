package authn

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/refreshtoken"
)

// ErrLocked: a staff member left the computer. Their password opens the session again.
var ErrLocked = errors.New("authn: the session is locked")

const (
	// BackgroundHeader marks requests the page makes by itself while nobody uses it.
	BackgroundHeader = "X-Background"
	// WhileLocked is the operation metadata of what still answers when the session is locked.
	WhileLocked = "while_locked"

	// Activity is written, and the lock checked, at most this often.
	activityStep = 30 * time.Second
)

// notice locks the session of a staff member who did nothing for too long. Otherwise this request counts as activity,
// unless the page made it by itself.
func (a *Authenticator) notice(ctx context.Context, session *ent.RefreshToken, isBackground bool) error {
	if session.LastActiveAt == nil {
		return nil
	}
	now := time.Now()
	idle := now.Sub(*session.LastActiveAt)
	if idle < activityStep {
		return nil
	}
	isStaff, err := a.Checker.IsStaff(ctx, session.Edges.Account)
	if err != nil {
		return err
	}
	if isStaff {
		minutes, err := a.IdleMinutes(ctx)
		if err != nil {
			return err
		}
		if idle >= time.Duration(minutes)*time.Minute {
			return ErrLocked
		}
	}
	if isBackground {
		return nil
	}
	// updated_at says when the refresh token was swapped, so it stays; and a swap in between wins.
	return a.DB.RefreshToken.Update().
		Where(refreshtoken.IDEQ(session.ID), refreshtoken.UpdatedAtEQ(session.UpdatedAt)).
		SetLastActiveAt(now).SetUpdatedAt(session.UpdatedAt).Exec(ctx)
}

func writeLocked(w io.Writer) {
	_ = json.NewEncoder(w).Encode(struct {
		huma.ErrorModel
		Code string `json:"code"`
	}{huma.ErrorModel{
		Title: http.StatusText(http.StatusForbidden), Status: http.StatusForbidden,
		Detail: "Màn hình đã khóa. Hãy nhập mật khẩu để tiếp tục.",
	}, "session_locked"})
}
