package rbac

import (
	"context"
	"slices"
	"sync/atomic"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/headdelegation"
	"preludehealth/backend/ent/predicate"
)

func isRunning(now time.Time) predicate.HeadDelegation {
	return headdelegation.And(headdelegation.RevokedAtIsNil(), headdelegation.StartsAtLTE(now), headdelegation.EndsAtGT(now))
}

// lentGrants are what others lent the account for now. A lender who loses the role, or may not work any more, can't lend it.
func (c *Checker) lentGrants(ctx context.Context, accountID int64, now time.Time) ([]Grant, error) {
	delegations, err := c.DB.HeadDelegation.Query().Where(headdelegation.ToAccountIDEQ(accountID), isRunning(now)).All(ctx)
	if err != nil {
		return nil, err
	}
	var lent []Grant
	for _, d := range delegations {
		held, err := c.DB.AccountRole.Query().Where(
			accountrole.AccountIDEQ(d.FromAccountID), accountrole.RoleIDEQ(d.RoleID),
			accountrole.HasAccountWith(account.WorkLockedAtIsNil()),
			accountrole.Or(accountrole.ExpiresAtIsNil(), accountrole.ExpiresAtGT(now)),
		).WithRole().All(ctx)
		if err != nil {
			return nil, err
		}
		var queue []activeRole
		for _, a := range held {
			queue = append(queue, activeRole{
				role: a.Edges.Role, scope: Scope(a.Context).Normalized(), expiresAt: minTime(a.ExpiresAt, &d.EndsAt),
			})
		}
		grants, err := c.roleGrants(ctx, queue, now)
		if err != nil {
			return nil, err
		}
		for i := range grants {
			grants[i].lentBy = d.FromAccountID
		}
		lent = append(lent, grants...)
	}
	return lent, nil
}

func own(grants []Grant) []Grant {
	return slices.DeleteFunc(slices.Clone(grants), func(g Grant) bool { return g.lentBy != 0 })
}

// resolveWithLent looks at the account's own grants first: a lent role only ever adds permissions.
func resolveWithLent(grants []Grant, perm Permission, check Scope, now time.Time) Decision {
	if decision := Resolve(own(grants), perm, check, now); decision.Allowed {
		return decision
	}
	return Resolve(grants, perm, check, now)
}

// allows says whether any of the permissions is held, and notes the lender when only a lent role gives it.
func allows(ctx context.Context, accountID int64, grants []Grant, check Scope, now time.Time, anyOf ...Permission) bool {
	var lender int64
	for _, perm := range anyOf {
		decision := resolveWithLent(grants, perm, check, now)
		if decision.Allowed && decision.lentBy == 0 {
			return true
		}
		if decision.Allowed && lender == 0 {
			lender = decision.lentBy
		}
	}
	if note, ok := ctx.Value(actingKey{}).(*acting); ok && lender != 0 && note.accountID == accountID {
		note.lender.Store(lender)
	}
	return lender != 0
}

type actingKey struct{}

type acting struct {
	accountID int64
	lender    atomic.Int64
}

// WithActing lets one request of the account remember whose lent permission it used, for the log.
func WithActing(ctx context.Context, accountID int64) context.Context {
	return context.WithValue(ctx, actingKey{}, &acting{accountID: accountID})
}

// ActingFor is whose lent permission the account used in this request, or nil.
func ActingFor(ctx context.Context, accountID int64) *int64 {
	note, ok := ctx.Value(actingKey{}).(*acting)
	if !ok || note.accountID != accountID {
		return nil
	}
	if lender := note.lender.Load(); lender != 0 {
		return &lender
	}
	return nil
}

// EndLending revokes what the account lent of a role it no longer has, and returns those delegations.
func EndLending(ctx context.Context, db *ent.Client, accountID, roleID int64) ([]*ent.HeadDelegation, error) {
	stillHeld, err := db.AccountRole.Query().Where(accountrole.AccountIDEQ(accountID), accountrole.RoleIDEQ(roleID)).Exist(ctx)
	if err != nil || stillHeld {
		return nil, err
	}
	now := time.Now()
	ended, err := db.HeadDelegation.Query().Where(headdelegation.FromAccountIDEQ(accountID), headdelegation.RoleIDEQ(roleID),
		headdelegation.RevokedAtIsNil(), headdelegation.EndsAtGT(now)).All(ctx)
	for _, d := range ended {
		if err := d.Update().SetRevokedAt(now).Exec(ctx); err != nil {
			return nil, err
		}
	}
	return ended, err
}
