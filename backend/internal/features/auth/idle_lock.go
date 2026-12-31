package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

// The lock itself is in platform/authn/idle.go, where every request passes.

type idleLockBody struct {
	Minutes *int `json:"minutes" doc:"The page locks after this long without input. Null for whoever isn't staff"`
}

// idleLock also tells the API that the person is still there: a page that only shows something makes no other request.
func (f *Feature) idleLock(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[idleLockBody], error) {
	isStaff, err := f.Checker.IsStaff(ctx, acc)
	if err != nil || !isStaff {
		return &rest.Body[idleLockBody]{}, err
	}
	minutes, err := settings.Number(ctx, f.DB, "staff_idle_minutes")
	return &rest.Body[idleLockBody]{Body: idleLockBody{&minutes}}, err
}

type UnlockInput struct {
	Body struct {
		Password string `json:"password" minLength:"1" maxLength:"128"`
	}
}

func (f *Feature) unlock(ctx context.Context, in *UnlockInput) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	if !f.Limiter.Allow(fmt.Sprintf("unlock:%d", p.Account.ID), 5, 5*time.Minute) {
		return nil, huma.Error429TooManyRequests("Bạn thử quá nhiều lần. Hãy thử lại sau 5 phút.")
	}
	entry := audit.By(p.Account.ID, "auth.session_unlocked").On("session", p.SessionID)
	isRight, err := authn.VerifyPassword(in.Body.Password, p.Account.Password)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không mở khóa được. Hãy thử lại.")
	}
	if !isRight {
		_ = entry.Denied().Record(ctx, f.DB)
		return nil, rest.Invalid("password", "Mật khẩu không đúng.")
	}
	if err := f.DB.RefreshToken.UpdateOneID(p.SessionID).SetLastActiveAt(time.Now()).Exec(ctx); err != nil {
		return nil, huma.Error500InternalServerError("Không mở khóa được. Hãy thử lại.")
	}
	_ = entry.Record(ctx, f.DB)
	return nil, nil
}
