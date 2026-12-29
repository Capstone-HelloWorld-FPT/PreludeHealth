package profile

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/storage"
)

type AvatarUploadInput struct {
	Body struct {
		Extension string `json:"extension,omitempty" enum:"jpg,jpeg,png,webp,avif" default:"webp"`
	}
}

type AvatarUploadResponse struct {
	Body struct {
		ObjectKey string    `json:"object_key"`
		UploadURL string    `json:"upload_url"`
		ExpiresAt time.Time `json:"expires_at"`
	}
}

type SetAvatarInput struct {
	Body struct {
		ObjectKey string `json:"object_key" minLength:"1" maxLength:"512"`
	}
}

func (f *Feature) createAvatarUpload(ctx context.Context, in *AvatarUploadInput) (*AvatarUploadResponse, error) {
	p, _ := authn.FromContext(ctx)
	ext := in.Body.Extension
	if ext == "" {
		ext = "webp"
	}
	key := fmt.Sprintf("avatars/%d/%s.%s", p.Account.ID, uuid.NewString(), ext)
	now := time.Now()
	ttl := 5 * time.Minute
	signedURL, err := f.S3.PresignPutURL(ctx, key, ttl)
	if err != nil {
		return nil, huma.Error500InternalServerError("Không tạo được liên kết tải ảnh đại diện. Hãy thử lại.")
	}
	resp := &AvatarUploadResponse{}
	resp.Body.ObjectKey = key
	resp.Body.UploadURL = signedURL
	resp.Body.ExpiresAt = now.Add(ttl)
	return resp, nil
}

func (f *Feature) setAvatar(ctx context.Context, in *SetAvatarInput) (*Response, error) {
	p, _ := authn.FromContext(ctx)
	prefix := fmt.Sprintf("avatars/%d/", p.Account.ID)
	key := strings.TrimSpace(in.Body.ObjectKey)
	if !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
		return nil, huma.Error422UnprocessableEntity("Khóa tệp ảnh đại diện không hợp lệ.")
	}
	oldKey := ""
	if p.Account.AvatarPath != nil {
		oldKey = *p.Account.AvatarPath
	}
	updated, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Account, error) {
		acc, err := tx.Account.UpdateOneID(p.Account.ID).SetAvatarPath(key).Save(ctx)
		if err != nil {
			return nil, err
		}
		if err := audit.By(p.Account.ID, "profile.avatar_updated").On("account", p.Account.ID).Record(ctx, tx.Client()); err != nil {
			return nil, err
		}
		return acc, nil
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không cập nhật được ảnh đại diện. Hãy thử lại.")
	}
	if oldKey != "" && oldKey != key && f.S3 != nil {
		if err := f.S3.Delete(ctx, oldKey); err != nil {
			slog.WarnContext(ctx, "old avatar could not be deleted", "key", oldKey, "err", err)
		}
	}
	resp := &Response{}
	resp.Body.Account = auth.ToAccountDTO(updated)
	return resp, nil
}

func (f *Feature) deleteAvatar(ctx context.Context, _ *struct{}) (*struct{}, error) {
	p, _ := authn.FromContext(ctx)
	var oldKey string
	err := db.WithTx(ctx, f.DB, func(tx *ent.Tx) error {
		var err error
		oldKey, err = ClearAvatar(ctx, tx.Client(), p.Account.ID, p.Account.ID)
		return err
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Không xóa được ảnh đại diện. Hãy thử lại.")
	}
	DeleteAvatarFile(ctx, f.S3, oldKey)
	return nil, nil
}

func ClearAvatar(ctx context.Context, client *ent.Client, actorID, accountID int64) (string, error) {
	owner, err := client.Account.Query().Where(account.IDEQ(accountID)).ForUpdate().Only(ctx)
	if err != nil {
		return "", err
	}
	if err := client.Account.UpdateOne(owner).ClearAvatarPath().Exec(ctx); err != nil {
		return "", err
	}
	oldKey := ""
	if owner.AvatarPath != nil {
		oldKey = *owner.AvatarPath
	}
	return oldKey, audit.By(actorID, "profile.avatar_removed").On("account", accountID).Record(ctx, client)
}

func DeleteAvatarFile(ctx context.Context, files *storage.S3, key string) {
	if key == "" || files == nil {
		return
	}
	if err := files.Delete(ctx, key); err != nil {
		slog.WarnContext(ctx, "avatar could not be deleted", "key", key, "err", err)
	}
}

// showAvatar proxies the image from the private imgproxy, with Cache-Control: private, no-store.
func (f *Feature) showAvatar(w http.ResponseWriter, r *http.Request) {
	p, _ := authn.FromContext(r.Context())
	if p.Account.AvatarPath == nil || *p.Account.AvatarPath == "" {
		authn.WriteProblem(w, http.StatusNotFound, "Tài khoản này chưa có ảnh đại diện.")
		return
	}

	format := storage.NegotiateFormat(r.Header.Get("Accept"))
	data, err := f.Imgproxy.Square(r.Context(), *p.Account.AvatarPath, 256, format)
	if err != nil {
		slog.ErrorContext(r.Context(), "avatar could not be loaded", "err", err)
		authn.WriteProblem(w, http.StatusBadGateway, "Không tải được ảnh đại diện. Hãy thử lại.")
		return
	}
	w.Header().Set("Content-Type", format.ContentType)
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
