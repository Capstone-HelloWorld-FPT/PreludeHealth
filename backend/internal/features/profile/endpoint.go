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
	fauth "preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	pauth "preludehealth/backend/internal/platform/auth"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/storage"
)

type UpdateInput struct {
	Body struct {
		FirstName     *string `json:"first_name,omitempty" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		MiddleName    *string `json:"middle_name,omitempty" maxLength:"100"`
		LastName      *string `json:"last_name,omitempty" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		BiologicalSex *string `json:"biological_sex,omitempty" enum:"male,female,intersex"`
		DateOfBirth   *string `json:"date_of_birth,omitempty" format:"date" doc:"YYYY-MM-DD"`
	}
}

type Response struct {
	Body struct {
		Account fauth.AccountDTO `json:"account"`
	}
}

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

type Feature struct {
	DB       *ent.Client
	Auth     *pauth.Authenticator
	S3       *storage.S3
	Imgproxy *storage.Imgproxy
}

func (f *Feature) Register(grp *huma.Group, mux *http.ServeMux) {
	client, authenticator, s3, imgproxy := f.DB, f.Auth, f.S3, f.Imgproxy
	huma.Register(grp, huma.Operation{
		OperationID: "profile-update",
		Method:      http.MethodPatch,
		Path:        "/profile",
		Summary:     "Update the authenticated account's profile",
		Tags:        []string{"Profile"},
	}, func(ctx context.Context, in *UpdateInput) (*Response, error) {
		p, _ := pauth.FromContext(ctx)
		var dateOfBirth time.Time
		if in.Body.DateOfBirth != nil {
			var err error
			if dateOfBirth, err = fauth.ParseDateOfBirth(*in.Body.DateOfBirth); err != nil {
				return nil, err
			}
		}

		updated, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.Account, error) {
			upd := tx.Account.UpdateOneID(p.Account.ID)
			var changed []string
			if in.Body.FirstName != nil {
				upd.SetFirstName(strings.TrimSpace(*in.Body.FirstName))
				changed = append(changed, "first_name")
			}
			if in.Body.MiddleName != nil {
				if name := strings.TrimSpace(*in.Body.MiddleName); name != "" {
					upd.SetMiddleName(name)
				} else {
					upd.ClearMiddleName()
				}
				changed = append(changed, "middle_name")
			}
			if in.Body.LastName != nil {
				upd.SetLastName(strings.TrimSpace(*in.Body.LastName))
				changed = append(changed, "last_name")
			}
			if in.Body.BiologicalSex != nil {
				upd.SetBiologicalSex(account.BiologicalSex(*in.Body.BiologicalSex))
				changed = append(changed, "biological_sex")
			}
			if in.Body.DateOfBirth != nil {
				upd.SetDateOfBirth(dateOfBirth)
				changed = append(changed, "date_of_birth")
			}
			acc, err := upd.Save(ctx)
			if err != nil {
				return nil, err
			}
			if len(changed) > 0 {
				if err := audit.By(p.Account.ID, "profile.updated").
					On("account", p.Account.ID).
					Changed(changed...).
					Record(ctx, tx.Client()); err != nil {
					return nil, err
				}
			}
			return acc, nil
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to update profile.")
		}

		resp := &Response{}
		resp.Body.Account = fauth.ToAccountDTO(updated)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "profile-avatar-upload-url",
		Method:        http.MethodPost,
		Path:          "/profile/avatar-uploads",
		Summary:       "Create a presigned S3 PUT URL for uploading a private avatar",
		Tags:          []string{"Profile"},
		DefaultStatus: http.StatusCreated,
	}, func(ctx context.Context, in *AvatarUploadInput) (*AvatarUploadResponse, error) {
		p, _ := pauth.FromContext(ctx)
		ext := in.Body.Extension
		if ext == "" {
			ext = "webp"
		}
		key := fmt.Sprintf("avatars/%d/%s.%s", p.Account.ID, uuid.NewString(), ext)
		now := time.Now()
		ttl := 5 * time.Minute
		signedURL, err := s3.PresignPutURL(ctx, key, ttl)
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to sign avatar upload URL.")
		}
		resp := &AvatarUploadResponse{}
		resp.Body.ObjectKey = key
		resp.Body.UploadURL = signedURL
		resp.Body.ExpiresAt = now.Add(ttl)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID: "profile-avatar-update",
		Method:      http.MethodPut,
		Path:        "/profile/avatar",
		Summary:     "Save an uploaded avatar object key onto the account",
		Tags:        []string{"Profile"},
	}, func(ctx context.Context, in *SetAvatarInput) (*Response, error) {
		p, _ := pauth.FromContext(ctx)
		prefix := fmt.Sprintf("avatars/%d/", p.Account.ID)
		key := strings.TrimSpace(in.Body.ObjectKey)
		if !strings.HasPrefix(key, prefix) || strings.Contains(key, "..") {
			return nil, huma.Error422UnprocessableEntity("Invalid avatar object key.")
		}
		oldKey := ""
		if p.Account.AvatarPath != nil {
			oldKey = *p.Account.AvatarPath
		}
		updated, err := db.WithTxValue(ctx, client, func(tx *ent.Tx) (*ent.Account, error) {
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
			return nil, huma.Error500InternalServerError("Failed to update avatar.")
		}
		if oldKey != "" && oldKey != key && s3 != nil {
			if err := s3.Delete(ctx, oldKey); err != nil {
				slog.WarnContext(ctx, "old avatar could not be deleted", "key", oldKey, "err", err)
			}
		}
		resp := &Response{}
		resp.Body.Account = fauth.ToAccountDTO(updated)
		return resp, nil
	})

	huma.Register(grp, huma.Operation{
		OperationID:   "profile-avatar-destroy",
		Method:        http.MethodDelete,
		Path:          "/profile/avatar",
		Summary:       "Remove the authenticated account's avatar",
		Tags:          []string{"Profile"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		p, _ := pauth.FromContext(ctx)
		oldKey := ""
		if p.Account.AvatarPath != nil {
			oldKey = *p.Account.AvatarPath
		}
		err := db.WithTx(ctx, client, func(tx *ent.Tx) error {
			if err := tx.Account.UpdateOneID(p.Account.ID).ClearAvatarPath().Exec(ctx); err != nil {
				return err
			}
			return audit.By(p.Account.ID, "profile.avatar_removed").On("account", p.Account.ID).Record(ctx, tx.Client())
		})
		if err != nil {
			return nil, huma.Error500InternalServerError("Failed to remove avatar.")
		}
		if oldKey != "" && s3 != nil {
			if err := s3.Delete(ctx, oldKey); err != nil {
				slog.WarnContext(ctx, "avatar could not be deleted", "key", oldKey, "err", err)
			}
		}
		return nil, nil
	})

	// Binary image proxy via private imgproxy with Cache-Control: private, no-store.
	mux.HandleFunc("GET /api/profile/avatar", authenticator.Handler(func(w http.ResponseWriter, r *http.Request) {
		p, _ := pauth.FromContext(r.Context())
		if p.Account.AvatarPath == nil || *p.Account.AvatarPath == "" {
			pauth.WriteProblem(w, http.StatusNotFound, "This account has no avatar.")
			return
		}

		format := storage.NegotiateFormat(r.Header.Get("Accept"))
		data, err := imgproxy.Square(r.Context(), *p.Account.AvatarPath, 256, format)
		if err != nil {
			slog.ErrorContext(r.Context(), "avatar could not be loaded", "err", err)
			pauth.WriteProblem(w, http.StatusBadGateway, "Failed to load the avatar.")
			return
		}
		w.Header().Set("Content-Type", format.ContentType)
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
	}))
}
