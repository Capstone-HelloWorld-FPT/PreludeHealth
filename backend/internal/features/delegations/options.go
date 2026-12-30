package delegations

import (
	"context"
	"errors"
	"slices"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/doctor"
	"preludehealth/backend/internal/platform/care"
	"preludehealth/backend/internal/platform/rbac"
	"preludehealth/backend/internal/platform/rest"
)

type LendableDTO struct {
	Account care.AccountRef `json:"account" doc:"Who holds the role"`
	Role    RoleRef         `json:"role"`
}

type StandInDTO struct {
	care.AccountRef
	From  string  `json:"from" format:"date" doc:"The earliest day they may start"`
	Until *string `json:"until" format:"date" doc:"The last day of their licence, if it ends"`
}

type delegationOptionsBody struct {
	Roles   []LendableDTO `json:"roles" doc:"Empty for an account that may only look, such as a stand-in"`
	Doctors []StandInDTO  `json:"doctors"`
}

// options is what the form offers. A head may manage delegations without seeing every account and role.
func (f *Feature) options(ctx context.Context, acc *ent.Account, _ *struct{}) (*rest.Body[delegationOptionsBody], error) {
	if err := f.RequirePermission(ctx, acc, rbac.HeadDelegationsManage); err != nil {
		return nil, err
	}
	out := delegationOptionsBody{Roles: []LendableDTO{}, Doctors: []StandInDTO{}}

	held, err := f.DB.AccountRole.Query().
		Where(accountrole.Or(accountrole.ExpiresAtIsNil(), accountrole.ExpiresAtGT(f.Now()))).
		WithAccount().WithRole().Order(ent.Asc(accountrole.FieldAccountID, accountrole.FieldRoleID)).All(ctx)
	if err != nil {
		return nil, err
	}
	mayLend := map[int64]bool{}
	for _, h := range held {
		if _, isKnown := mayLend[h.RoleID]; !isKnown {
			err := f.Checker.RequireMayChangeRole(ctx, acc, h.RoleID)
			if err != nil && !errors.Is(err, rbac.ErrForbidden) {
				return nil, err
			}
			mayLend[h.RoleID] = err == nil
		}
		option := LendableDTO{care.ToAccountRef(h.Edges.Account), RoleRef{h.RoleID, h.Edges.Role.Label}}
		// Somebody can hold a role twice, for two scopes.
		if mayLend[h.RoleID] && !slices.Contains(out.Roles, option) {
			out.Roles = append(out.Roles, option)
		}
	}

	doctors, err := f.DB.Doctor.Query().Where(
		doctor.PractisingSinceNotNil(), doctor.HasAccountWith(account.StatusEQ(account.StatusActive)),
		doctor.Or(doctor.LicenseExpiresOnIsNil(), doctor.LicenseExpiresOnGTE(f.Today())),
	).WithAccount().Order(ent.Asc(doctor.FieldAccountID)).All(ctx)
	if err != nil {
		return nil, err
	}
	for _, d := range doctors {
		out.Doctors = append(out.Doctors, StandInDTO{
			AccountRef: care.ToAccountRef(d.Edges.Account),
			From:       care.AddMonths(*d.PractisingSince, minMonthsPractising).Format(time.DateOnly),
			Until:      care.Day(d.LicenseExpiresOn),
		})
	}
	return rest.OK(out)
}
