// Package clinicsettings lets the clinic decide its details, numbers and choices, one version per change. platform/settings
// lists them and reads the value in force.
package clinicsettings

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/clinicsetting"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

type Feature struct {
	*care.Clinic
}

func (f *Feature) Register(grp *huma.Group) {
	rest.Add(grp, "Clinic settings", "settings-list", http.MethodGet, "/settings", "List the clinic's settings", 200, f.list)
	rest.Add(grp, "Clinic settings", "settings-save", http.MethodPut, "/settings/{key}", "Change a setting", 200, f.save)
	rest.Add(grp, "Clinic settings", "clinic-show", http.MethodGet, "/clinic", "Show who the clinic is and how to reach it", 200, f.showClinic)
	rest.Add(grp, "Clinic settings", "clinic-save", http.MethodPut, "/clinic", "Change who the clinic is and how to reach it", 200, f.saveClinic)
}

type SettingDTO struct {
	Key       string           `json:"key"`
	Label     string           `json:"label"`
	Kind      string           `json:"kind" enum:"clinical,technical" doc:"Decides which permission may change it"`
	Value     any              `json:"value" doc:"What somebody saved, or null"`
	Choices   []string         `json:"choices" doc:"The words to choose from. Empty for a number or a switch"`
	IsSwitch  bool             `json:"is_switch"`
	Suggested any              `json:"suggested" doc:"What to fill the form in with, or null"`
	Effect    string           `json:"effect" enum:"must_set,suggested,default" doc:"What applies while nobody has saved a value: only default does"`
	VersionNo *int             `json:"version_no"`
	Reason    *string          `json:"reason"`
	ChangedBy *care.AccountRef `json:"changed_by"`
	ChangedAt *time.Time       `json:"changed_at"`
}

type settingsBody struct {
	Settings []SettingDTO `json:"settings"`
}

type settingBody struct {
	Setting SettingDTO `json:"setting"`
}

func permissionFor(kind string) rbac.Permission {
	if kind == settings.Technical {
		return rbac.ClinicSettingsManage
	}
	return rbac.ClinicClinicalSettingsManage
}

func (f *Feature) list(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[settingsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage, rbac.ClinicClinicalSettingsManage); err != nil {
		return nil, err
	}
	// The newest version of a key comes last, so it is the one that stays in the map.
	versions, err := f.DB.ClinicSetting.Query().Order(ent.Asc(clinicsetting.FieldVersionNo)).WithChanger().All(ctx)
	if err != nil {
		return nil, err
	}
	latest := make(map[string]*ent.ClinicSetting)
	for _, version := range versions {
		latest[version.Key] = version
	}
	out := make([]SettingDTO, len(settings.All))
	for i, definition := range settings.All {
		out[i] = toDTO(definition, latest[definition.Key])
	}
	return rest.OK(settingsBody{out})
}

func toDTO(d settings.Definition, saved *ent.ClinicSetting) SettingDTO {
	dto := SettingDTO{Key: d.Key, Label: d.Label, Kind: d.Kind, Suggested: d.Preset, Effect: d.Effect, Choices: d.Choices(), IsSwitch: d.IsSwitch()}
	if saved != nil {
		dto.Value = saved.Value
		dto.VersionNo, dto.Reason, dto.ChangedAt = &saved.VersionNo, saved.Reason, &saved.CreatedAt
		dto.ChangedBy = &care.AccountRef{ID: saved.ChangedBy, FullName: care.AccountName(saved.Edges.Changer)}
	}
	return dto
}

type SaveInput struct {
	Key  string `path:"key"`
	Body struct {
		Value  any    `json:"value" doc:"A whole number, a boolean or a word, as the setting needs"`
		Reason string `json:"reason,omitempty" maxLength:"500" doc:"Required to change a value in force, even a default"`
	}
}

func (f *Feature) save(ctx context.Context, acc *ent.Account, in *SaveInput) (*rest.Body[settingBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage, rbac.ClinicClinicalSettingsManage); err != nil {
		return nil, err
	}
	definition, ok := settings.Find(in.Key)
	if !ok {
		return nil, huma.Error404NotFound("Không tìm thấy cài đặt này.")
	}
	if err := f.RequirePermission(ctx, acc, permissionFor(definition.Kind)); err != nil {
		return nil, err
	}
	if problem := definition.Problem(in.Body.Value); problem != "" {
		return nil, rest.Invalid("value", problem)
	}
	value, err := json.Marshal(in.Body.Value)
	if err != nil {
		return nil, err
	}

	var saved *ent.ClinicSetting
	err = f.InTx(ctx, func(db *ent.Client) error {
		if err := f.saveVersion(ctx, db, acc, definition, value, strings.TrimSpace(in.Body.Reason)); err != nil {
			return err
		}
		// Read before the lock is released, or the answer could be somebody else's change.
		saved, err = db.ClinicSetting.Query().Where(clinicsetting.KeyEQ(definition.Key)).
			Order(ent.Desc(clinicsetting.FieldVersionNo)).WithChanger().First(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(settingBody{toDTO(definition, saved)})
}

func (f *Feature) saveVersion(
	ctx context.Context, db *ent.Client, acc *ent.Account, definition settings.Definition, value json.RawMessage, reason string,
) error {
	// One save of a setting at a time, or two could take the same version number.
	if _, err := db.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", definition.Key); err != nil {
		return err
	}
	latest, err := settings.Latest(ctx, db, definition.Key)
	if err != nil {
		return err
	}
	versionNo := 1
	if latest != nil {
		if string(latest.Value) == string(value) && (latest.Reason == nil && reason == "" || latest.Reason != nil && *latest.Reason == reason) {
			return nil
		}
		versionNo = latest.VersionNo + 1
	}
	if reason == "" && (latest != nil || definition.Effect == settings.EffectDefault) {
		return rest.Invalid("reason", "Cần ghi lý do khi thay đổi giá trị đang áp dụng.")
	}

	if err := requireRange(ctx, db, definition.Key, value); err != nil {
		return err
	}

	create := db.ClinicSetting.Create().
		SetKey(definition.Key).SetVersionNo(versionNo).SetValue(value).SetChangedBy(acc.ID).SetCreatedAt(f.Now())
	if reason != "" {
		create.SetReason(reason)
	}
	if err := create.Exec(ctx); err != nil {
		return err
	}
	return audit.By(acc.ID, "setting.changed").On("setting", definition.Key).Record(ctx, db)
}

// ranges are the settings that only make sense when the first is below the second.
var ranges = [][2]string{
	{"training_systolic_min", "training_systolic_max"}, {"training_pulse_min", "training_pulse_max"},
}

// requireRange: with its limits the wrong way round, nobody could be trained at all.
func requireRange(ctx context.Context, db *ent.Client, key string, value json.RawMessage) error {
	for _, r := range ranges {
		if key != r[0] && key != r[1] {
			continue
		}
		var saved int
		if err := json.Unmarshal(value, &saved); err != nil {
			return err
		}
		other, message := r[1], "Giá trị này phải nhỏ hơn mức cao nhất."
		if key == r[1] {
			other, message = r[0], "Giá trị này phải lớn hơn mức thấp nhất."
		}
		limit, isSet, err := settings.NumberIfSet(ctx, db, other)
		if err != nil {
			return err
		}
		if isSet && (key == r[0]) != (saved < limit) || isSet && saved == limit {
			return rest.Invalid("value", message)
		}
	}
	return nil
}
