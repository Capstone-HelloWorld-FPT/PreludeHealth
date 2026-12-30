package care

import (
	"context"

	"preludehealth/backend/internal/platform/rbac"
)

type Title string

const (
	TitleHead           Title = "head"
	TitleSecondApprover Title = "second_approver"
	TitleDoctor         Title = "doctor"
	TitleTherapist      Title = "therapist"
	TitleReception      Title = "reception"
	TitleAdmin          Title = "admin"
)

type TitleRule struct {
	Permission rbac.Permission
	Title      Title
}

type Titles struct {
	checker *rbac.Checker
	allowed map[int64]func(rbac.Permission) bool
}

func (c *Clinic) Titles() *Titles {
	return &Titles{checker: c.Checker, allowed: map[int64]func(rbac.Permission) bool{}}
}

func (t *Titles) Of(ctx context.Context, accountID *int64, rules ...TitleRule) (*Title, error) {
	if accountID == nil {
		return nil, nil
	}
	allows, isKnown := t.allowed[*accountID]
	if !isKnown {
		var err error
		if allows, err = t.checker.Assigned(ctx, *accountID); err != nil {
			return nil, err
		}
		t.allowed[*accountID] = allows
	}
	for _, rule := range rules {
		if allows(rule.Permission) {
			return &rule.Title, nil
		}
	}
	return nil, nil
}
