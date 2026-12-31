// Package terms publishes the versions of the terms of use, and asks patients, representatives and relatives to accept the
// one in force. Staff accept none.
package terms

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/termsversion"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type Feature struct {
	*care.Clinic
}

// RegisterPublic: anybody may read the terms before signing in.
func (f *Feature) RegisterPublic(grp *huma.Group) {
	huma.Register(grp, huma.Operation{
		OperationID: "list-terms", Method: http.MethodGet, Path: "/terms", Summary: "Every version of the terms of use",
		Tags: []string{"Terms"},
	}, f.list)
}

func (f *Feature) Register(grp *huma.Group) {
	rest.Add(grp, "Terms", "publish-terms", http.MethodPost, "/terms", "Publish the next version of the terms of use", 201, f.publish)
	rest.Add(grp, "Terms", "show-terms-to-accept", http.MethodGet, "/terms/acceptance", "The version the caller still has to accept", 200, f.toAccept)
	rest.Add(grp, "Terms", "accept-terms", http.MethodPut, "/terms/acceptance", "Accept the version in force", 204, f.accept)
}

type TermsVersionDTO struct {
	Version     int       `json:"version"`
	State       string    `json:"state" enum:"upcoming,in_force,past"`
	Content     string    `json:"content" doc:"Plain text"`
	Changes     *string   `json:"changes" doc:"What is different from the version before"`
	EffectiveOn string    `json:"effective_on" format:"date"`
	PublishedAt time.Time `json:"published_at"`
}

func toDTO(v *ent.TermsVersion, inForce int) TermsVersionDTO {
	state := "in_force"
	if v.VersionNo > inForce {
		state = "upcoming"
	} else if v.VersionNo < inForce {
		state = "past"
	}
	return TermsVersionDTO{v.VersionNo, state, v.Content, v.Changes, v.EffectiveOn.Format(time.DateOnly), v.CreatedAt}
}

// InForce is the newest version whose day has come.
func InForce(ctx context.Context, db *ent.Client, now time.Time) (*ent.TermsVersion, error) {
	return db.TermsVersion.Query().Where(termsversion.EffectiveOnLTE(care.DateOf(now))).
		Order(ent.Desc(termsversion.FieldVersionNo)).First(ctx)
}

// Accept stores which version the account accepted, and logs it once.
func Accept(ctx context.Context, db *ent.Client, accountID int64, versionNo int, now time.Time) error {
	version := strconv.Itoa(versionNo)
	changed, err := db.Account.Update().
		Where(account.IDEQ(accountID), account.Or(account.TermsVersionIsNil(), account.TermsVersionNEQ(version))).
		SetTermsVersion(version).SetTermsAcceptedAt(now).Save(ctx)
	if err != nil || changed == 0 {
		return err
	}
	return audit.By(accountID, "terms.accepted").On("account", accountID).With(map[string]any{"version": versionNo}).Record(ctx, db)
}

// Due is the version the account still has to accept, or nothing.
func (f *Feature) Due(ctx context.Context, acc *ent.Account) (*ent.TermsVersion, error) {
	current, err := InForce(ctx, f.DB, f.Now())
	if ent.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if acc.TermsVersion != nil && *acc.TermsVersion == strconv.Itoa(current.VersionNo) {
		return nil, nil
	}
	isStaff, err := f.Checker.IsStaff(ctx, acc)
	if err != nil || isStaff {
		return nil, err
	}
	return current, nil
}

type termsBody struct {
	Versions []TermsVersionDTO `json:"versions" doc:"Newest first"`
}

func (f *Feature) list(ctx context.Context, _ *struct{}) (*rest.Body[termsBody], error) {
	failedErr := huma.Error500InternalServerError("Không tải được điều khoản. Hãy thử lại.")
	current, err := InForce(ctx, f.DB, f.Now())
	if err != nil {
		return nil, failedErr
	}
	all, err := f.DB.TermsVersion.Query().Order(ent.Desc(termsversion.FieldVersionNo)).All(ctx)
	if err != nil {
		return nil, failedErr
	}
	out := make([]TermsVersionDTO, len(all))
	for i, v := range all {
		out[i] = toDTO(v, current.VersionNo)
	}
	return rest.OK(termsBody{out})
}

type toAcceptBody struct {
	Terms *TermsVersionDTO `json:"terms" doc:"Null when nothing is left to accept"`
}

func (f *Feature) toAccept(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[toAcceptBody], error) {
	due, err := f.Due(ctx, acc)
	if err != nil || due == nil {
		return &rest.Body[toAcceptBody]{}, err
	}
	dto := toDTO(due, due.VersionNo)
	return rest.OK(toAcceptBody{&dto})
}

type AcceptTermsBody struct {
	Version int `json:"version" doc:"The one that was read"`
}

func (f *Feature) accept(ctx context.Context, acc *ent.Account, in *rest.Body[AcceptTermsBody]) (*struct{}, error) {
	return nil, f.InTx(ctx, func(db *ent.Client) error {
		current, err := InForce(ctx, db, f.Now())
		if err != nil {
			return err
		}
		if in.Body.Version != current.VersionNo {
			return rest.Refuse("terms_changed", "Điều khoản vừa có phiên bản khác. Hãy tải lại trang và đọc bản mới.")
		}
		return Accept(ctx, db, acc.ID, current.VersionNo, f.Now())
	})
}

type PublishTermsBody struct {
	ClientKey   uuid.UUID `json:"client_key"`
	Content     string    `json:"content" minLength:"1" pattern:"\\S" maxLength:"50000" doc:"The whole text, not only what changed"`
	Changes     string    `json:"changes" minLength:"1" pattern:"\\S" maxLength:"5000"`
	EffectiveOn string    `json:"effective_on" format:"date" doc:"At least the setting terms_notice_days from today"`
}

type termsVersionBody struct {
	Terms TermsVersionDTO `json:"terms"`
}

// publish tells everybody who has to accept the terms; notices that stay unread are emailed.
func (f *Feature) publish(ctx context.Context, acc *ent.Account, in *rest.Body[PublishTermsBody]) (*rest.Body[termsVersionBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage); err != nil {
		return nil, err
	}
	id, err := f.Once(ctx, acc.ID, in.Body.ClientKey, "terms.publish", func(db *ent.Client) (uuid.UUID, error) {
		// One at a time, or two could take the same version number.
		if _, err := db.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext('terms_versions'))"); err != nil {
			return uuid.Nil, err
		}
		notice, err := settings.Number(ctx, db, "terms_notice_days")
		if err != nil {
			return uuid.Nil, err
		}
		day, earliest := care.ParseDay(in.Body.EffectiveOn), f.Today().AddDate(0, 0, notice)
		if day.Before(earliest) {
			return uuid.Nil, rest.Invalid("effective_on",
				"Phải báo trước "+strconv.Itoa(notice)+" ngày: sớm nhất là "+earliest.Format("02/01/2006")+".")
		}
		latest, err := db.TermsVersion.Query().Order(ent.Desc(termsversion.FieldVersionNo)).First(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		// On the same day the newer one wins, which is how a mistake in an upcoming version is corrected.
		if day.Before(latest.EffectiveOn) {
			return uuid.Nil, rest.Invalid("effective_on",
				"Bản trước áp dụng từ "+latest.EffectiveOn.Format("02/01/2006")+", nên bản này không được sớm hơn.")
		}
		made, err := db.TermsVersion.Create().SetVersionNo(latest.VersionNo + 1).SetContent(strings.TrimSpace(in.Body.Content)).
			SetChanges(strings.TrimSpace(in.Body.Changes)).SetEffectiveOn(day).SetPublishedBy(acc.ID).SetCreatedAt(f.Now()).Save(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		if err := f.tellEverybody(ctx, db, day); err != nil {
			return uuid.Nil, err
		}
		return made.ID, audit.By(acc.ID, "terms.published").On("terms_version", made.ID).
			With(map[string]any{"version": made.VersionNo}).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	made, err := f.DB.TermsVersion.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	current, err := InForce(ctx, f.DB, f.Now())
	if err != nil {
		return nil, err
	}
	return rest.OK(termsVersionBody{toDTO(made, current.VersionNo)})
}

// tellEverybody skips staff, who accept no terms.
// shortcut: up to two queries for each account, fine for some thousands; ask for all the staff at once beyond that.
func (f *Feature) tellEverybody(ctx context.Context, db *ent.Client, day time.Time) error {
	accounts, err := db.Account.Query().Where(account.StatusEQ(account.StatusActive)).All(ctx)
	if err != nil {
		return err
	}
	var ids []int64
	for _, acc := range accounts {
		isStaff, err := f.Checker.In(db).IsStaff(ctx, acc)
		if err != nil {
			return err
		}
		if !isStaff {
			ids = append(ids, acc.ID)
		}
	}
	return f.Tell(ctx, db, care.Notice{
		Type: "terms.published", Title: "Điều khoản sử dụng sẽ đổi từ ngày " + day.Format("02/01/2006"),
		Body: "Hãy đọc bản mới và nội dung thay đổi ở trang Điều khoản sử dụng. Đến ngày đó, ứng dụng sẽ hỏi bạn đồng ý lại.",
	}, ids...)
}
