package rbac

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"preludehealth/backend/ent"
	"preludehealth/backend/ent/account"
	"preludehealth/backend/ent/accountrole"
	"preludehealth/backend/ent/headdelegation"
	"preludehealth/backend/ent/permissionnode"
	"preludehealth/backend/ent/predicate"
	"preludehealth/backend/ent/role"
	"preludehealth/backend/ent/roleparent"
)

var ErrForbidden = errors.New("forbidden")

type Checker struct {
	DB          *ent.Client
	SuperAdmins []string
}

func (c *Checker) IsSuperAdmin(acc *ent.Account) bool {
	return acc != nil && acc.EmailVerifiedAt != nil && c.ListsSuperAdmin(acc.Email)
}

// ListsSuperAdmin says whether the server names this email. Whoever signs up with it still has to verify it.
func (c *Checker) ListsSuperAdmin(email string) bool {
	return slices.ContainsFunc(c.SuperAdmins, func(listed string) bool {
		return strings.EqualFold(listed, strings.TrimSpace(email))
	})
}

// IsStaff says whether the clinic gave the account a role or a permission of its own. Someone whose work is locked is
// like any patient.
func (c *Checker) IsStaff(ctx context.Context, acc *ent.Account) (bool, error) {
	if c.IsSuperAdmin(acc) {
		return true, nil
	}
	if acc.WorkLockedAt != nil {
		return false, nil
	}
	now := time.Now()
	hasRole, err := c.DB.AccountRole.Query().Where(accountrole.AccountIDEQ(acc.ID),
		accountrole.Or(accountrole.ExpiresAtIsNil(), accountrole.ExpiresAtGT(now))).Exist(ctx)
	if err != nil || hasRole {
		return hasRole, err
	}
	return c.DB.PermissionNode.Query().Where(
		permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount), permissionnode.SubjectIDEQ(acc.ID),
		permissionnode.AllowedEQ(true), permissionnode.Or(permissionnode.ExpiresAtIsNil(), permissionnode.ExpiresAtGT(now)),
	).Exist(ctx)
}

func (c *Checker) Can(ctx context.Context, acc *ent.Account, perm Permission, scope Scope) (bool, error) {
	if c.IsSuperAdmin(acc) {
		return true, nil
	}
	now := time.Now()
	grants, err := c.grantsOf(ctx, acc.ID, now)
	if err != nil {
		return false, err
	}
	return allows(ctx, acc.ID, grants, scope, now, perm), nil
}

func (c *Checker) RequireAny(ctx context.Context, acc *ent.Account, anyOf ...Permission) error {
	if c.IsSuperAdmin(acc) {
		return nil
	}
	now := time.Now()
	grants, err := c.grantsOf(ctx, acc.ID, now)
	if err != nil {
		return err
	}
	if allows(ctx, acc.ID, grants, Global(), now, anyOf...) {
		return nil
	}
	return ErrForbidden
}

func (c *Checker) Decisions(ctx context.Context, acc *ent.Account, scope Scope) ([]Decision, error) {
	now := time.Now()
	if c.IsSuperAdmin(acc) {
		out := make([]Decision, 0, len(All()))
		for _, perm := range All() {
			out = append(out, SuperAdminDecision(perm))
		}
		return out, nil
	}
	grants, err := c.grantsOf(ctx, acc.ID, now)
	if err != nil {
		return nil, err
	}
	out := make([]Decision, 0, len(All()))
	for _, perm := range All() {
		out = append(out, resolveWithLent(grants, perm, scope, now))
	}
	return out, nil
}

func (c *Checker) Assigned(ctx context.Context, accountID int64) (func(Permission) bool, error) {
	now := time.Now()
	grants, err := c.grantsOf(ctx, accountID, now)
	if err != nil {
		return nil, err
	}
	return func(perm Permission) bool { return Resolve(grants, perm, Global(), now).Allowed }, nil
}

// In returns a checker that reads through this client, so it can join a transaction.
func (c *Checker) In(client *ent.Client) *Checker {
	return &Checker{DB: client, SuperAdmins: c.SuperAdmins}
}

// Holders returns the active accounts that hold any of the permissions everywhere, super admins included.
func (c *Checker) Holders(ctx context.Context, anyOf ...Permission) ([]*ent.Account, error) {
	accounts := c.DB.Account.Query().Where(account.StatusEQ(account.StatusActive)).Order(ent.Asc(account.FieldID))

	// Nearly every account is a patient's, with nothing but the default role. One question answers for all of them.
	switch err := c.RequireAny(ctx, &ent.Account{}, anyOf...); {
	case errors.Is(err, ErrForbidden):
		var direct, assigned, standIns []int64
		err := c.DB.PermissionNode.Query().Where(permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount)).
			Unique(true).Select(permissionnode.FieldSubjectID).Scan(ctx, &direct)
		if err != nil {
			return nil, err
		}
		if err := c.DB.AccountRole.Query().Unique(true).Select(accountrole.FieldAccountID).Scan(ctx, &assigned); err != nil {
			return nil, err
		}
		err = c.DB.HeadDelegation.Query().Where(isRunning(time.Now())).Unique(true).
			Select(headdelegation.FieldToAccountID).Scan(ctx, &standIns)
		if err != nil {
			return nil, err
		}
		candidates := []predicate.Account{account.IDIn(slices.Concat(direct, assigned, standIns)...)}
		for _, email := range c.SuperAdmins {
			candidates = append(candidates, account.EmailEqualFold(email))
		}
		accounts.Where(account.Or(candidates...))
	case err != nil:
		return nil, err
	}

	rows, err := accounts.All(ctx)
	if err != nil {
		return nil, err
	}
	var holders []*ent.Account
	for _, acc := range rows {
		switch err := c.RequireAny(ctx, acc, anyOf...); {
		case err == nil:
			holders = append(holders, acc)
		case !errors.Is(err, ErrForbidden):
			return nil, err
		}
	}
	return holders, nil
}

// WouldCreateCycle reports whether making parentRoleID a parent of roleID would create a cycle.
func (c *Checker) WouldCreateCycle(ctx context.Context, roleID, parentRoleID int64) (bool, error) {
	if roleID == parentRoleID {
		return true, nil
	}
	links, err := c.DB.RoleParent.Query().
		Select(roleparent.FieldRoleID, roleparent.FieldParentRoleID).
		All(ctx)
	if err != nil {
		return false, err
	}
	parentsByRole := make(map[int64][]int64, len(links))
	for _, link := range links {
		parentsByRole[link.RoleID] = append(parentsByRole[link.RoleID], link.ParentRoleID)
	}
	visited := map[int64]bool{parentRoleID: true}
	queue := []int64{parentRoleID}
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		for _, next := range parentsByRole[curr] {
			if next == roleID {
				return true, nil
			}
			if !visited[next] {
				visited[next] = true
				queue = append(queue, next)
			}
		}
	}
	return false, nil
}

// UpsertNode updates an existing permission_node matching (subject, node, scope) or creates a new one.
func UpsertNode(
	ctx context.Context,
	client *ent.Client,
	subjectType permissionnode.SubjectType,
	subjectID int64,
	pat Pattern,
	allowed bool,
	scope Scope,
	expiresAt *time.Time,
) (*ent.PermissionNode, error) {
	id, err := client.PermissionNode.Create().
		SetSubjectType(subjectType).
		SetSubjectID(subjectID).
		SetNode(string(pat)).
		SetAllowed(allowed).
		SetContext(map[string]string(scope.Normalized())).
		SetNillableExpiresAt(expiresAt).
		OnConflictColumns(
			permissionnode.FieldSubjectType, permissionnode.FieldSubjectID, permissionnode.FieldNode, permissionnode.FieldContext,
		).
		Update(func(u *ent.PermissionNodeUpsert) {
			u.UpdateAllowed().UpdateExpiresAt().UpdateUpdatedAt()
		}).
		ID(ctx)
	if err != nil {
		return nil, err
	}
	return client.PermissionNode.Get(ctx, id)
}

type activeRole struct {
	role      *ent.Role
	scope     Scope
	expiresAt *time.Time
}

func (c *Checker) grantsOf(ctx context.Context, accountID int64, now time.Time) ([]Grant, error) {
	var grants []Grant

	// 1. Direct account permission nodes.
	directNodes, err := c.DB.PermissionNode.Query().
		Where(
			permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeAccount),
			permissionnode.SubjectIDEQ(accountID),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}
	isLocked, err := c.DB.Account.Query().Where(account.IDEQ(accountID), account.WorkLockedAtNotNil()).Exist(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range directNodes {
		// Whoever may not work any more keeps what every account has, and what was denied to them.
		if isLocked && n.Allowed {
			continue
		}
		grants = append(grants, Grant{
			Pattern:   NewPattern(n.Node),
			Allowed:   n.Allowed,
			Source:    Source{Type: SourceDirectAccount},
			Scope:     Scope(n.Context).Normalized(),
			ExpiresAt: n.ExpiresAt,
		})
	}

	// 2. Active account_roles + implicit default role, expanded via scoped/expiring role_parents.
	assignments, err := c.DB.AccountRole.Query().
		Where(accountrole.AccountIDEQ(accountID)).
		WithRole().
		All(ctx)
	if err != nil {
		return nil, err
	}

	var queue []activeRole
	for _, a := range assignments {
		if isLocked || a.ExpiresAt != nil && !a.ExpiresAt.After(now) {
			continue
		}
		if a.Edges.Role != nil {
			queue = append(queue, activeRole{
				role:      a.Edges.Role,
				scope:     Scope(a.Context).Normalized(),
				expiresAt: a.ExpiresAt,
			})
		}
	}
	if def, err := c.DB.Role.Query().Where(role.NameEQ(RoleDefault)).Only(ctx); err == nil && def != nil {
		queue = append(queue, activeRole{role: def, scope: Global()})
	} else if !ent.IsNotFound(err) {
		return nil, err
	}

	roleGrants, err := c.roleGrants(ctx, queue, now)
	if err != nil {
		return nil, err
	}
	if isLocked {
		return slices.Concat(grants, roleGrants), nil
	}
	lent, err := c.lentGrants(ctx, accountID, now)
	if err != nil {
		return nil, err
	}
	return slices.Concat(grants, roleGrants, lent), nil
}

// roleGrants returns the grants of the given roles and of every parent they inherit from.
func (c *Checker) roleGrants(ctx context.Context, queue []activeRole, now time.Time) ([]Grant, error) {
	if len(queue) == 0 {
		return nil, nil
	}
	allLinks, err := c.DB.RoleParent.Query().WithParent().All(ctx)
	if err != nil {
		return nil, err
	}
	parentsByRole := make(map[int64][]*ent.RoleParent, len(allLinks))
	for _, link := range allLinks {
		if link.ExpiresAt != nil && !link.ExpiresAt.After(now) {
			continue
		}
		if link.Edges.Parent != nil {
			parentsByRole[link.RoleID] = append(parentsByRole[link.RoleID], link)
		}
	}

	var grants []Grant
	var collected []activeRole
	seenDepth := make(map[int64]int)
	for len(queue) > 0 {
		curr := queue[0]
		queue = queue[1:]
		collected = append(collected, curr)

		if seenDepth[curr.role.ID] > 16 {
			continue
		}
		seenDepth[curr.role.ID]++

		for _, link := range parentsByRole[curr.role.ID] {
			merged, ok := curr.scope.Intersect(Scope(link.Context).Normalized())
			if !ok {
				continue
			}
			queue = append(queue, activeRole{
				role:      link.Edges.Parent,
				scope:     merged,
				expiresAt: minTime(curr.expiresAt, link.ExpiresAt),
			})
		}
	}

	if len(collected) == 0 {
		return grants, nil
	}

	roleIDSet := make(map[int64]struct{}, len(collected))
	roleIDs := make([]int64, 0, len(collected))
	for _, ar := range collected {
		if _, ok := roleIDSet[ar.role.ID]; !ok {
			roleIDSet[ar.role.ID] = struct{}{}
			roleIDs = append(roleIDs, ar.role.ID)
		}
	}

	roleNodes, err := c.DB.PermissionNode.Query().
		Where(
			permissionnode.SubjectTypeEQ(permissionnode.SubjectTypeRole),
			permissionnode.SubjectIDIn(roleIDs...),
		).
		All(ctx)
	if err != nil {
		return nil, err
	}
	nodesByRole := make(map[int64][]*ent.PermissionNode, len(roleIDs))
	for _, n := range roleNodes {
		nodesByRole[n.SubjectID] = append(nodesByRole[n.SubjectID], n)
	}

	for _, ar := range collected {
		for _, n := range nodesByRole[ar.role.ID] {
			merged, ok := ar.scope.Intersect(Scope(n.Context).Normalized())
			if !ok {
				continue
			}
			grants = append(grants, Grant{
				Pattern:   NewPattern(n.Node),
				Allowed:   n.Allowed,
				Source:    FromRole(ar.role.Name, ar.role.Weight),
				Scope:     merged,
				ExpiresAt: minTime(ar.expiresAt, n.ExpiresAt),
			})
		}
	}
	return grants, nil
}
