package clinicsettings

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"preludehealth/backend/ent"
	"preludehealth/backend/internal/platform/audit"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
	"preludehealth/backend/internal/platform/settings"
)

// profileKey isn't in settings.All, so the list of settings never shows it.
const profileKey = "clinic_profile"

type ClinicProfile struct {
	Name            string           `json:"name" minLength:"1" pattern:"\\S" maxLength:"200"`
	LicenseNo       string           `json:"license_no" minLength:"1" pattern:"\\S" maxLength:"100" doc:"The number of its operating license"`
	Scope           string           `json:"scope" minLength:"1" pattern:"\\S" maxLength:"2000" doc:"What the license lets it do"`
	Phone           string           `json:"phone" minLength:"1" maxLength:"30"`
	DutyPhone       string           `json:"duty_phone" minLength:"1" maxLength:"30" doc:"Whoever is on duty answers it"`
	NearbyHospitals []NearbyHospital `json:"nearby_hospitals" maxItems:"10" nullable:"false" doc:"Where to go in an emergency, the first choice first"`
}

type NearbyHospital struct {
	Name    string `json:"name" minLength:"1" pattern:"\\S" maxLength:"200"`
	Phone   string `json:"phone" minLength:"1" maxLength:"30"`
	Address string `json:"address,omitempty" maxLength:"300"`
}

type clinicProfileBody struct {
	Clinic *ClinicProfile `json:"clinic" doc:"Null until somebody filled it in"`
}

// showClinic is for everybody who signed in: a patient has to know whom to call.
func (f *Feature) showClinic(ctx context.Context, _ *ent.Account, _ *struct{}) (*rest.Body[clinicProfileBody], error) {
	_, profile, err := latestProfile(ctx, f.DB)
	if err != nil {
		return nil, err
	}
	return rest.OK(clinicProfileBody{profile})
}

func latestProfile(ctx context.Context, db *ent.Client) (versionNo int, _ *ClinicProfile, _ error) {
	saved, err := settings.Latest(ctx, db, profileKey)
	if err != nil || saved == nil {
		return 0, nil, err
	}
	var profile ClinicProfile
	if err := json.Unmarshal(saved.Value, &profile); err != nil {
		return 0, nil, err
	}
	return saved.VersionNo, &profile, nil
}

// Phone is the clinic's number, or empty until somebody filled it in.
func Phone(ctx context.Context, db *ent.Client) (string, error) {
	_, profile, err := latestProfile(ctx, db)
	if err != nil || profile == nil {
		return "", err
	}
	return profile.Phone, nil
}

func (f *Feature) saveClinic(ctx context.Context, acc *ent.Account, in *rest.Body[ClinicProfile]) (*rest.Body[clinicProfileBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.ClinicSettingsManage); err != nil {
		return nil, err
	}
	profile := in.Body
	if err := profile.clean(); err != nil {
		return nil, err
	}
	value, err := json.Marshal(profile)
	if err != nil {
		return nil, err
	}
	err = f.InTx(ctx, func(db *ent.Client) error {
		// One save at a time, or two could take the same version number.
		if _, err := db.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtext($1))", profileKey); err != nil {
			return err
		}
		versionNo, current, err := latestProfile(ctx, db)
		if err != nil || current != nil && reflect.DeepEqual(*current, profile) {
			return err
		}
		err = db.ClinicSetting.Create().SetKey(profileKey).SetVersionNo(versionNo + 1).SetValue(value).
			SetChangedBy(acc.ID).SetCreatedAt(f.Now()).Exec(ctx)
		if err != nil {
			return err
		}
		return audit.By(acc.ID, "clinic.changed").On("setting", profileKey).Record(ctx, db)
	})
	if err != nil {
		return nil, err
	}
	return rest.OK(clinicProfileBody{&profile})
}

var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,15}$`)

// clean trims the details and keeps only the digits of a phone number, or says which number is wrong.
func (p *ClinicProfile) clean() error {
	p.Name, p.LicenseNo, p.Scope = strings.TrimSpace(p.Name), strings.TrimSpace(p.LicenseNo), strings.TrimSpace(p.Scope)
	phones := map[string]*string{"phone": &p.Phone, "duty_phone": &p.DutyPhone}
	for i := range p.NearbyHospitals {
		hospital := &p.NearbyHospitals[i]
		hospital.Name, hospital.Address = strings.TrimSpace(hospital.Name), strings.TrimSpace(hospital.Address)
		phones[fmt.Sprintf("nearby_hospitals[%d].phone", i)] = &hospital.Phone
	}
	for field, phone := range phones {
		*phone = strings.NewReplacer(" ", "", ".", "", "-", "", "(", "", ")", "").Replace(*phone)
		if !phonePattern.MatchString(*phone) {
			return rest.Invalid(field, "Hãy nhập số điện thoại gồm 8 đến 15 chữ số.")
		}
	}
	return nil
}
