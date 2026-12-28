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
	ModuleAccounts     Module = "accounts"
	ModuleRoles        Module = "roles"
	ModuleClinic       Module = "clinic"
	ModulePatients     Module = "patients"
	ModuleAppointments Module = "appointments"
	ModuleGuidelines   Module = "guidelines"
	ModuleDataBreaches Module = "data_breaches"
	ModuleAuditLogs    Module = "audit_logs"
)

type Permission string

const (
	AccountsView                 Permission = "accounts.view"
	AccountsUpdate               Permission = "accounts.update"
	AccountsRolesManage          Permission = "accounts.roles.manage"
	AccountsPermissionsManage    Permission = "accounts.permissions.manage"
	RolesView                    Permission = "roles.view"
	RolesCreate                  Permission = "roles.create"
	RolesUpdate                  Permission = "roles.update"
	RolesDelete                  Permission = "roles.delete"
	PatientsView                 Permission = "patients.view"
	PatientsCreate               Permission = "patients.create"
	PatientsUpdate               Permission = "patients.update"
	PatientsRecordsView          Permission = "patients.records.view"
	PatientsRecordsExport        Permission = "patients.records.export"
	ClinicSettingsManage         Permission = "clinic.settings.manage"
	ClinicClinicalSettingsManage Permission = "clinic.clinical_settings.manage"
	ClinicShiftsManage           Permission = "clinic.shifts.manage"

	RoadmapsView             Permission = "patients.roadmaps.view"
	RoadmapsViewAll          Permission = "patients.roadmaps.view_all"
	RoadmapsApprove          Permission = "patients.roadmaps.approve"
	TherapyOrdersManage      Permission = "patients.therapy_orders.manage"
	ProposalsSend            Permission = "patients.proposals.send"
	ProposalsDecide          Permission = "patients.proposals.decide"
	VisitsManage             Permission = "patients.visits.manage"
	HandoversWrite           Permission = "patients.handovers.write"
	TherapySessionsRecord    Permission = "patients.therapy_sessions.record"
	DoctorChangesDecide      Permission = "patients.doctor_changes.decide"
	ClosuresDecide           Permission = "patients.closures.decide"
	TreatmentConsentsRecord  Permission = "patients.treatment_consents.record"
	TreatmentConsentsDecide  Permission = "patients.treatment_consents.decide"
	AppointmentsManage       Permission = "appointments.manage"
	AppointmentsStaffAssign  Permission = "appointments.staff.assign"
	AppointmentsCoversAssign Permission = "appointments.covers.assign"
	DataBreachesReport       Permission = "data_breaches.report"
	DataBreachesManage       Permission = "data_breaches.manage"
	DataBreachesConclude     Permission = "data_breaches.conclude"

	GuidelinesView    Permission = "guidelines.view"
	GuidelinesImport  Permission = "guidelines.import"
	GuidelinesEdit    Permission = "guidelines.edit"
	GuidelinesReview  Permission = "guidelines.review"
	GuidelinesPublish Permission = "guidelines.publish"
	GuidelinesArchive Permission = "guidelines.archive"
	GuidelinesAsk     Permission = "guidelines.ask"
	AuditLogsView     Permission = "audit_logs.view"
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
	{Node: ClinicSettingsManage, Module: ModuleClinic, Label: "Change technical settings", Description: "See every setting and change the technical ones.", Sensitive: true},
	{Node: ClinicClinicalSettingsManage, Module: ModuleClinic, Label: "Change clinical settings", Description: "See every setting and change the numbers and choices that treatment depends on.", Sensitive: true},
	{Node: ClinicShiftsManage, Module: ModuleClinic, Label: "Plan shifts", Description: "Decide when doctors and therapists work."},
	{Node: PatientsView, Module: ModulePatients, Label: "View patients", Description: "See patients' administrative details."},
	{Node: PatientsCreate, Module: ModulePatients, Label: "Register patients", Description: "Create patient records."},
	{Node: PatientsUpdate, Module: ModulePatients, Label: "Update patients", Description: "Edit patient administrative details."},
	{Node: PatientsRecordsView, Module: ModulePatients, Label: "View medical records", Description: "Read visits, diagnoses, and results.", Sensitive: true},
	{Node: PatientsRecordsExport, Module: ModulePatients, Label: "Export medical records", Description: "Export medical records.", Sensitive: true},
	{Node: RoadmapsView, Module: ModulePatients, Label: "View treatment roadmaps", Description: "See the examinations, roadmap, therapy orders and handover notes of the patients they treat.", Sensitive: true},
	{Node: RoadmapsViewAll, Module: ModulePatients, Label: "View every patient's roadmap", Description: "See every patient's examinations and approved roadmaps, and hear about work that waits too long. Each view is logged.", Sensitive: true},
	{Node: RoadmapsApprove, Module: ModulePatients, Label: "Approve treatment roadmaps", Description: "Approve, reject and pause their patients' roadmaps, and confirm the stage and consent behind them.", Sensitive: true},
	{Node: TherapyOrdersManage, Module: ModulePatients, Label: "Order therapy", Description: "Order therapy for their patients, and cancel it.", Sensitive: true},
	{Node: ProposalsSend, Module: ModulePatients, Label: "Propose changes to a roadmap", Description: "Send the main doctor a proposal about a patient they treat."},
	{Node: ProposalsDecide, Module: ModulePatients, Label: "Decide proposals", Description: "Accept or turn down what therapists propose about their patients.", Sensitive: true},
	{Node: VisitsManage, Module: ModulePatients, Label: "Manage their patients' visits", Description: "See, book, change and cancel visits of the patients they treat, and record examinations."},
	{Node: TherapySessionsRecord, Module: ModulePatients, Label: "Record therapy sessions", Description: "Record how the sessions of the patients they treat went.", Sensitive: true},
	{Node: HandoversWrite, Module: ModulePatients, Label: "Write handover notes", Description: "Write the note for whoever takes over a patient they treat."},
	{Node: DoctorChangesDecide, Module: ModulePatients, Label: "Decide main doctor changes", Description: "Approve or turn down giving a patient another main doctor, and write the handover for one who left.", Sensitive: true},
	{Node: ClosuresDecide, Module: ModulePatients, Label: "Approve ending a treatment early", Description: "Approve or turn down ending the treatment of a patient who can't be reached, stops without signing, or whose doctor stops.", Sensitive: true},
	{Node: TreatmentConsentsRecord, Module: ModulePatients, Label: "Record treatment consents", Description: "Record at the desk what a patient decided about a treatment roadmap."},
	{Node: TreatmentConsentsDecide, Module: ModulePatients, Label: "Decide for patients who can't", Description: "Agree to or refuse treatment for a patient who can't decide and has no representative.", Sensitive: true},
	{Node: AppointmentsManage, Module: ModuleAppointments, Label: "Manage appointments", Description: "Book, change and cancel visits and sessions, and phone patients."},
	{Node: AppointmentsStaffAssign, Module: ModuleAppointments, Label: "Assign staff to patients", Description: "Choose the first main doctor, ask for another main doctor, and assign or change therapists."},
	{Node: AppointmentsCoversAssign, Module: ModuleAppointments, Label: "Arrange covering doctors", Description: "See every visit, and have another doctor cover one."},
	{Node: GuidelinesView, Module: ModuleGuidelines, Label: "View guidelines", Description: "Sign in to Prelude Studio and see guidelines, including unpublished drafts."},
	{Node: GuidelinesImport, Module: ModuleGuidelines, Label: "Import guidelines", Description: "Add guidelines, upload their PDFs and extracted text, and discard drafts."},
	{Node: GuidelinesEdit, Module: ModuleGuidelines, Label: "Edit guidelines", Description: "Correct extracted text and guidelines' details."},
	{Node: GuidelinesReview, Module: ModuleGuidelines, Label: "Review guidelines", Description: "Approve extracted content as faithful to the source."},
	{Node: GuidelinesPublish, Module: ModuleGuidelines, Label: "Publish guidelines", Description: "Make an approved revision searchable, or go back to an earlier one.", Sensitive: true},
	{Node: GuidelinesArchive, Module: ModuleGuidelines, Label: "Archive guidelines", Description: "Withdraw a published guideline from search.", Sensitive: true},
	{Node: GuidelinesAsk, Module: ModuleGuidelines, Label: "Ask the guidelines", Description: "Search published guidelines and get answers that cite them."},
	{Node: DataBreachesReport, Module: ModuleDataBreaches, Label: "Report data breaches", Description: "Report a leak of personal data."},
	{Node: DataBreachesManage, Module: ModuleDataBreaches, Label: "Follow up data breaches", Description: "See reported leaks and record what was done about them.", Sensitive: true},
	{Node: DataBreachesConclude, Module: ModuleDataBreaches, Label: "Conclude data breaches", Description: "Follow up reported leaks, and conclude how serious each one is.", Sensitive: true},
	{Node: AuditLogsView, Module: ModuleAuditLogs, Label: "View audit logs", Description: "Read append-only audit logs.", Sensitive: true},
}

var modules = []struct {
	key   Module
	label string
}{
	{ModuleAccounts, "Account management"},
	{ModuleRoles, "Role management"},
	{ModuleClinic, "Clinic setup"},
	{ModulePatients, "Patient management"},
	{ModuleAppointments, "Appointments and staff assignment"},
	{ModuleGuidelines, "Guideline library"},
	{ModuleDataBreaches, "Data breaches"},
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
