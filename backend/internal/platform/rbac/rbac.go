package rbac

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"strings"
	"time"
)

const RoleDefault = "account"

type Module string

const (
	ModuleAccounts   Module = "accounts"
	ModuleRoles      Module = "roles"
	ModulePatients   Module = "patients"
	ModuleGuidelines Module = "guidelines"
	ModuleAuditLogs  Module = "audit_logs"
)

type Permission string

const (
	AccountsView              Permission = "accounts.view"
	AccountsUpdate            Permission = "accounts.update"
	AccountsRolesManage       Permission = "accounts.roles.manage"
	AccountsPermissionsManage Permission = "accounts.permissions.manage"
	RolesView                 Permission = "roles.view"
	RolesCreate               Permission = "roles.create"
	RolesUpdate               Permission = "roles.update"
	RolesDelete               Permission = "roles.delete"
	PatientsView              Permission = "patients.view"
	PatientsCreate            Permission = "patients.create"
	PatientsUpdate            Permission = "patients.update"
	PatientsRecordsView       Permission = "patients.records.view"
	PatientsRecordsExport     Permission = "patients.records.export"
	GuidelinesView            Permission = "guidelines.view"
	GuidelinesImport          Permission = "guidelines.import"
	GuidelinesEdit            Permission = "guidelines.edit"
	GuidelinesReview          Permission = "guidelines.review"
	GuidelinesPublish         Permission = "guidelines.publish"
	GuidelinesArchive         Permission = "guidelines.archive"
	GuidelinesAsk             Permission = "guidelines.ask"
	AuditLogsView             Permission = "audit_logs.view"
)

type Pattern string

const Everything Pattern = "*"

func NewPattern(raw string) Pattern { return Pattern(strings.ToLower(strings.TrimSpace(raw))) }

type Definition struct {
	Node        Permission `json:"node"`
	Module      Module     `json:"module"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
	Sensitive   bool       `json:"sensitive"`
}

var definitions = []Definition{
	{Node: AccountsView, Module: ModuleAccounts, Label: "View accounts", Description: "See accounts and their roles."},
	{Node: AccountsUpdate, Module: ModuleAccounts, Label: "Edit accounts", Description: "Update account profile details."},
	{Node: AccountsRolesManage, Module: ModuleAccounts, Label: "Assign roles", Description: "Add or remove roles on accounts.", Sensitive: true},
	{Node: AccountsPermissionsManage, Module: ModuleAccounts, Label: "Manage account permissions", Description: "Set direct permission nodes on accounts.", Sensitive: true},
	{Node: RolesView, Module: ModuleRoles, Label: "View roles", Description: "See roles, inheritance, and permission nodes."},
	{Node: RolesCreate, Module: ModuleRoles, Label: "Create roles", Description: "Create custom roles and weights.", Sensitive: true},
	{Node: RolesUpdate, Module: ModuleRoles, Label: "Edit roles", Description: "Update role details, permissions, and parents.", Sensitive: true},
	{Node: RolesDelete, Module: ModuleRoles, Label: "Delete roles", Description: "Remove custom roles.", Sensitive: true},
	{Node: PatientsView, Module: ModulePatients, Label: "View patients", Description: "See patients' administrative details."},
	{Node: PatientsCreate, Module: ModulePatients, Label: "Register patients", Description: "Create patient records."},
	{Node: PatientsUpdate, Module: ModulePatients, Label: "Update patients", Description: "Edit patient administrative details."},
	{Node: PatientsRecordsView, Module: ModulePatients, Label: "View medical records", Description: "Read visits, diagnoses, and results.", Sensitive: true},
	{Node: PatientsRecordsExport, Module: ModulePatients, Label: "Export medical records", Description: "Export medical records.", Sensitive: true},
	{Node: GuidelinesView, Module: ModuleGuidelines, Label: "View guidelines", Description: "Sign in to Prelude Studio and see guidelines, including unpublished drafts."},
	{Node: GuidelinesImport, Module: ModuleGuidelines, Label: "Import guidelines", Description: "Add guidelines, upload their PDFs and extracted text, and discard drafts."},
	{Node: GuidelinesEdit, Module: ModuleGuidelines, Label: "Edit guidelines", Description: "Correct extracted text and guidelines' details."},
	{Node: GuidelinesReview, Module: ModuleGuidelines, Label: "Review guidelines", Description: "Approve extracted content as faithful to the source."},
	{Node: GuidelinesPublish, Module: ModuleGuidelines, Label: "Publish guidelines", Description: "Make an approved revision searchable, or go back to an earlier one.", Sensitive: true},
	{Node: GuidelinesArchive, Module: ModuleGuidelines, Label: "Archive guidelines", Description: "Withdraw a published guideline from search.", Sensitive: true},
	{Node: GuidelinesAsk, Module: ModuleGuidelines, Label: "Ask the guidelines", Description: "Search published guidelines and get answers that cite them."},
	{Node: AuditLogsView, Module: ModuleAuditLogs, Label: "View audit logs", Description: "Read append-only audit logs.", Sensitive: true},
}

var modules = []struct {
	key   Module
	label string
}{
	{ModuleAccounts, "Account management"},
	{ModuleRoles, "Role management"},
	{ModulePatients, "Patient management"},
	{ModuleGuidelines, "Guideline library"},
	{ModuleAuditLogs, "Audit log"},
}

func All() []Permission {
	out := make([]Permission, len(definitions))
	for i, d := range definitions {
		out[i] = d.Node
	}
	return out
}

type Catalog struct {
	SuperWildcard Pattern         `json:"super_wildcard"`
	Modules       []ModuleCatalog `json:"modules"`
}

type ModuleCatalog struct {
	Key         Module       `json:"key"`
	Label       string       `json:"label"`
	Wildcard    Pattern      `json:"wildcard"`
	Permissions []Definition `json:"permissions"`
}

func NewCatalog() Catalog {
	c := Catalog{SuperWildcard: Everything}
	for _, m := range modules {
		entry := ModuleCatalog{Key: m.key, Label: m.label, Wildcard: Pattern(m.key + ".*")}
		for _, d := range definitions {
			if d.Module == m.key {
				entry.Permissions = append(entry.Permissions, d)
			}
		}
		c.Modules = append(c.Modules, entry)
	}
	return c
}

type Scope map[string]string

func Global() Scope { return Scope{} }

func (s Scope) Normalized() Scope {
	out := make(Scope, len(s))
	for k, v := range s {
		k, v = strings.ToLower(strings.TrimSpace(k)), strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

func (s Scope) AppliesTo(check Scope) bool {
	for k, v := range s {
		if got, ok := check[k]; !ok || got != v {
			return false
		}
	}
	return true
}

func (s Scope) Intersect(other Scope) (Scope, bool) {
	out := make(Scope, len(s)+len(other))
	maps.Copy(out, s)
	for k, v := range other {
		if existing, ok := out[k]; ok && existing != v {
			return nil, false
		}
		out[k] = v
	}
	return out, true
}

func (s Scope) Equal(other Scope) bool {
	return maps.Equal(s.Normalized(), other.Normalized())
}

type SourceType string

const (
	SourceSuperAdmin    SourceType = "super_admin"
	SourceDirectAccount SourceType = "direct_account"
	SourceRole          SourceType = "role"
)

type Source struct {
	Type   SourceType `json:"type"`
	Name   *string    `json:"name,omitempty"`
	Weight *int32     `json:"weight,omitempty"`
}

func FromRole(name string, weight int32) Source {
	return Source{Type: SourceRole, Name: &name, Weight: &weight}
}

type Grant struct {
	Pattern   Pattern    `json:"pattern"`
	Allowed   bool       `json:"allowed"`
	Source    Source     `json:"source"`
	Scope     Scope      `json:"context"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type Decision struct {
	Permission     Permission `json:"node"`
	Allowed        bool       `json:"allowed"`
	MatchedPattern *Pattern   `json:"matched_pattern"`
	Source         *Source    `json:"source"`
	ExpiresAt      *time.Time `json:"expires_at"`
}

func SuperAdminDecision(p Permission) Decision {
	everything := Everything
	return Decision{Permission: p, Allowed: true, MatchedPattern: &everything, Source: &Source{Type: SourceSuperAdmin}}
}

func (p Pattern) IsKnown() bool {
	return slices.ContainsFunc(definitions, func(d Definition) bool {
		_, ok := p.coverageOf(d.Node)
		return ok
	})
}

// Resolve evaluates permission purely from grants:
// direct > role weight > scope specificity > pattern specificity > deny beats allow.
func Resolve(grants []Grant, perm Permission, check Scope, now time.Time) Decision {
	var winner *Grant
	var best precedence
	for i := range grants {
		g := &grants[i]
		if !g.isActive(now) || !g.Scope.AppliesTo(check) {
			continue
		}
		if rank, ok := g.precedence(perm); ok && (winner == nil || rank.compare(best) >= 0) {
			winner, best = g, rank
		}
	}
	if winner == nil {
		return Decision{Permission: perm}
	}
	return Decision{
		Permission:     perm,
		Allowed:        winner.Allowed,
		MatchedPattern: &winner.Pattern,
		Source:         &winner.Source,
		ExpiresAt:      winner.ExpiresAt,
	}
}

type coverage struct {
	exact bool
	depth int
}

func (c coverage) compare(o coverage) int {
	return cmp.Or(cmpBool(c.exact, o.exact), cmp.Compare(c.depth, o.depth))
}

func (p Pattern) coverageOf(perm Permission) (coverage, bool) {
	node := string(perm)
	if string(p) == node {
		return coverage{exact: true}, true
	}
	prefix, wildcard := strings.CutSuffix(string(p), "*")
	if !wildcard {
		return coverage{}, false
	}
	ok := prefix == "" || (strings.HasSuffix(prefix, ".") && strings.HasPrefix(node, prefix))
	return coverage{depth: strings.Count(prefix, ".")}, ok
}

func (g Grant) isActive(now time.Time) bool { return g.ExpiresAt == nil || g.ExpiresAt.After(now) }

type precedence struct {
	isDirect    bool
	roleWeight  int32
	specificity int
	coverage    coverage
	isDeny      bool
}

func (p precedence) compare(o precedence) int {
	return cmp.Or(
		cmpBool(p.isDirect, o.isDirect),
		cmp.Compare(p.roleWeight, o.roleWeight),
		cmp.Compare(p.specificity, o.specificity),
		p.coverage.compare(o.coverage),
		cmpBool(p.isDeny, o.isDeny),
	)
}

func (g Grant) precedence(perm Permission) (precedence, bool) {
	cov, ok := g.Pattern.coverageOf(perm)
	rank := precedence{specificity: len(g.Scope), coverage: cov, isDeny: !g.Allowed}
	switch g.Source.Type {
	case SourceSuperAdmin:
		rank.isDirect, rank.roleWeight = true, math.MaxInt32
	case SourceDirectAccount:
		rank.isDirect = true
	case SourceRole:
		if g.Source.Weight != nil {
			rank.roleWeight = *g.Source.Weight
		}
	}
	return rank, ok
}

func cmpBool(a, b bool) int {
	if a == b {
		return 0
	}
	if a {
		return 1
	}
	return -1
}

func minTime(a, b *time.Time) *time.Time {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	if a.Before(*b) {
		return a
	}
	return b
}
