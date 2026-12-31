// Package profile lets people change their own details and avatar.
package profile

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/internal/features/auth"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/authn"
	"preludehealth/backend/internal/platform/db"
	"preludehealth/backend/internal/platform/storage"
)

type Feature struct {
	DB       *ent.Client
	Auth     *authn.Authenticator
	S3       *storage.S3
	Imgproxy *storage.Imgproxy
}

func (f *Feature) Register(grp *huma.Group, mux *http.ServeMux) {
	huma.Register(grp, huma.Operation{
		OperationID: "profile-update",
		Method:      http.MethodPatch,
		Path:        "/profile",
		Summary:     "Update the authenticated account's profile",
		Tags:        []string{"Profile"},
	}, f.update)

	huma.Register(grp, huma.Operation{
		OperationID:   "profile-avatar-upload-url",
		Method:        http.MethodPost,
		Path:          "/profile/avatar-uploads",
		Summary:       "Create a presigned S3 PUT URL for uploading a private avatar",
		Tags:          []string{"Profile"},
		DefaultStatus: http.StatusCreated,
	}, f.createAvatarUpload)

	huma.Register(grp, huma.Operation{
		OperationID: "profile-avatar-update",
		Method:      http.MethodPut,
		Path:        "/profile/avatar",
		Summary:     "Save an uploaded avatar object key onto the account",
		Tags:        []string{"Profile"},
	}, f.setAvatar)

	huma.Register(grp, huma.Operation{
		OperationID:   "profile-avatar-destroy",
		Method:        http.MethodDelete,
		Path:          "/profile/avatar",
		Summary:       "Remove the authenticated account's avatar",
		Tags:          []string{"Profile"},
		DefaultStatus: http.StatusNoContent,
	}, f.deleteAvatar)

	mux.HandleFunc("GET /api/profile/avatar", f.Auth.Handler(f.showAvatar))
}

type UpdateInput struct {
	Body struct {
		FirstName     *string `json:"first_name,omitempty" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		MiddleName    *string `json:"middle_name,omitempty" maxLength:"100"`
		LastName      *string `json:"last_name,omitempty" minLength:"1" maxLength:"100" pattern:"\\S" patternDescription:"some text"`
		BiologicalSex *string `json:"biological_sex,omitempty" enum:"male,female,intersex"`
		DateOfBirth   *string `json:"date_of_birth,omitempty" format:"date" doc:"YYYY-MM-DD"`
	}
}

// requireMayRename: the clinic enters the names of its staff, so patients see the name on their papers.
func (f *Feature) requireMayRename(ctx context.Context, acc *ent.Account, in *UpdateInput) error {
	isChanged := func(sent *string, now string) bool { return sent != nil && strings.TrimSpace(*sent) != now }
	middle := ""
	if acc.MiddleName != nil {
		middle = *acc.MiddleName
	}
	if !isChanged(in.Body.FirstName, acc.FirstName) && !isChanged(in.Body.MiddleName, middle) && !isChanged(in.Body.LastName, acc.LastName) {
		return nil
	}
	hasRole, err := f.DB.AccountRole.Query().Where(accountrole.AccountIDEQ(acc.ID)).Exist(ctx)
	if err != nil {
		return huma.Error500InternalServerError("Không cập nhật được hồ sơ. Hãy thử lại.")
	}
	if hasRole {
		return huma.Error409Conflict("Họ tên nhân viên do Quản trị nhập. Hãy nhờ Quản trị sửa giúp bạn.")
	}
	return nil
}

type Response struct {
	Body struct {
		Account auth.AccountDTO `json:"account"`
	}
}

func (f *Feature) update(ctx context.Context, in *UpdateInput) (*Response, error) {
	p, _ := authn.FromContext(ctx)
	var dateOfBirth time.Time
	if in.Body.DateOfBirth != nil {
		var err error
		if dateOfBirth, err = auth.ParseDateOfBirth(*in.Body.DateOfBirth); err != nil {
			return nil, err
		}
	}

	if err := f.requireMayRename(ctx, p.Account, in); err != nil {
		return nil, err
	}

	updated, err := db.WithTxValue(ctx, f.DB, func(tx *ent.Tx) (*ent.Account, error) {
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
		return nil, huma.Error500InternalServerError("Không cập nhật được hồ sơ. Hãy thử lại.")
	}

	resp := &Response{}
	resp.Body.Account = auth.ToAccountDTO(updated)
	return resp, nil
}
