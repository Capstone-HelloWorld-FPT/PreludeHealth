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
	ModuleIncidents    Module = "incidents"
	ModuleOutages      Module = "outages"
	ModuleAuditLogs    Module = "audit_logs"
	ModuleComplaints   Module = "complaints"
	ModuleDataRequests Module = "data_requests"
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
	HeadDelegationsManage        Permission = "clinic.head_delegations.manage"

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
	IncidentsReport          Permission = "incidents.report"
	IncidentsHandle          Permission = "incidents.handle"
	OutagesManage            Permission = "outages.manage"

	GuidelinesView    Permission = "guidelines.view"
	GuidelinesImport  Permission = "guidelines.import"
	GuidelinesEdit    Permission = "guidelines.edit"
	GuidelinesReview  Permission = "guidelines.review"
	GuidelinesPublish Permission = "guidelines.publish"
	GuidelinesArchive Permission = "guidelines.archive"
	GuidelinesAsk     Permission = "guidelines.ask"
	AuditLogsView     Permission = "audit_logs.view"

	ComplaintsReceive        Permission = "complaints.receive"
	ComplaintsManage         Permission = "complaints.manage"
	ComplaintsClinicalAnswer Permission = "complaints.clinical.answer"
	ComplaintsHeadAnswer     Permission = "complaints.head.answer"

	DataRequestsReceive        Permission = "data_requests.receive"
	DataRequestsManage         Permission = "data_requests.manage"
	DataRequestsClinicalAnswer Permission = "data_requests.clinical.answer"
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
	{Node: AccountsView, Module: ModuleAccounts, Label: "Xem tài khoản", Description: "Xem danh sách tài khoản và vai trò."},
	{Node: AccountsUpdate, Module: ModuleAccounts, Label: "Sửa tài khoản", Description: "Tạo tài khoản nhân viên, sửa họ tên, khóa và mở khóa phần làm việc.", Sensitive: true},
	{Node: AccountsRolesManage, Module: ModuleAccounts, Label: "Gán vai trò", Description: "Thêm hoặc gỡ vai trò của tài khoản.", Sensitive: true},
	{Node: AccountsPermissionsManage, Module: ModuleAccounts, Label: "Quản trị quyền tài khoản", Description: "Đặt quyền trực tiếp cho tài khoản.", Sensitive: true},
	{Node: RolesView, Module: ModuleRoles, Label: "Xem vai trò", Description: "Xem vai trò, quan hệ kế thừa và các quyền."},
	{Node: RolesCreate, Module: ModuleRoles, Label: "Tạo vai trò", Description: "Tạo vai trò tùy chỉnh và đặt mức ưu tiên.", Sensitive: true},
	{Node: RolesUpdate, Module: ModuleRoles, Label: "Sửa vai trò", Description: "Cập nhật thông tin, quyền và vai trò kế thừa của vai trò.", Sensitive: true},
	{Node: RolesDelete, Module: ModuleRoles, Label: "Xóa vai trò", Description: "Xóa vai trò tùy chỉnh.", Sensitive: true},
	{Node: ClinicSettingsManage, Module: ModuleClinic, Label: "Đổi cài đặt kỹ thuật", Description: "Xem mọi cài đặt và thay đổi các cài đặt kỹ thuật.", Sensitive: true},
	{Node: ClinicClinicalSettingsManage, Module: ModuleClinic, Label: "Đổi cài đặt chuyên môn", Description: "Xem mọi cài đặt và thay đổi các thông số ảnh hưởng đến điều trị.", Sensitive: true},
	{Node: ClinicShiftsManage, Module: ModuleClinic, Label: "Xếp ca làm việc", Description: "Quyết định lịch làm việc của bác sĩ và kỹ thuật viên."},
	{Node: HeadDelegationsManage, Module: ModuleClinic, Label: "Ủy quyền khi trưởng khoa vắng", Description: "Cho bác sĩ khác tạm giữ một vai trò mà chính bạn đang có đủ quyền, và thu hồi.", Sensitive: true},
	{Node: PatientsView, Module: ModulePatients, Label: "Xem người bệnh", Description: "Xem thông tin hành chính của người bệnh."},
	{Node: PatientsCreate, Module: ModulePatients, Label: "Đăng ký người bệnh", Description: "Tạo hồ sơ người bệnh mới."},
	{Node: PatientsUpdate, Module: ModulePatients, Label: "Sửa thông tin người bệnh", Description: "Cập nhật thông tin hành chính của người bệnh."},
	{Node: PatientsRecordsView, Module: ModulePatients, Label: "Xem hồ sơ bệnh án", Description: "Đọc lần khám, chẩn đoán và kết quả.", Sensitive: true},
	{Node: PatientsRecordsExport, Module: ModulePatients, Label: "Xuất hồ sơ bệnh án", Description: "Xuất dữ liệu hồ sơ bệnh án.", Sensitive: true},
	{Node: RoadmapsView, Module: ModulePatients, Label: "Xem lộ trình điều trị", Description: "Xem hồ sơ khám, lộ trình, chỉ định tập và ghi chú bàn giao của người bệnh đang phụ trách.", Sensitive: true},
	{Node: RoadmapsViewAll, Module: ModulePatients, Label: "Xem lộ trình của mọi người bệnh", Description: "Xem hồ sơ khám và lộ trình đã duyệt của mọi người bệnh, và nhận cảnh báo khi việc chờ quá lâu. Mỗi lần xem đều được ghi nhật ký.", Sensitive: true},
	{Node: RoadmapsApprove, Module: ModulePatients, Label: "Duyệt lộ trình điều trị", Description: "Duyệt, từ chối và tạm dừng lộ trình của người bệnh, đồng thời xác nhận giai đoạn và đồng ý điều trị.", Sensitive: true},
	{Node: TherapyOrdersManage, Module: ModulePatients, Label: "Tạo chỉ định tập", Description: "Chỉ định tập cho người bệnh và hủy chỉ định.", Sensitive: true},
	{Node: ProposalsSend, Module: ModulePatients, Label: "Đề nghị sửa lộ trình", Description: "Gửi đề nghị cho bác sĩ chính về người bệnh đang phụ trách."},
	{Node: ProposalsDecide, Module: ModulePatients, Label: "Quyết định đề nghị", Description: "Chấp nhận hoặc từ chối đề nghị của kỹ thuật viên về người bệnh đang phụ trách.", Sensitive: true},
	{Node: VisitsManage, Module: ModulePatients, Label: "Quản lý lịch khám của người bệnh", Description: "Xem, đặt, đổi và hủy lịch khám của người bệnh đang phụ trách, và ghi nhận lần khám."},
	{Node: TherapySessionsRecord, Module: ModulePatients, Label: "Ghi nhận buổi tập", Description: "Ghi nhận kết quả các buổi tập và điểm lượng giá của người bệnh đang phụ trách.", Sensitive: true},
	{Node: HandoversWrite, Module: ModulePatients, Label: "Viết bàn giao", Description: "Viết ghi chú bàn giao cho người tiếp nhận người bệnh đang phụ trách."},
	{Node: DoctorChangesDecide, Module: ModulePatients, Label: "Duyệt đổi bác sĩ chính", Description: "Duyệt hoặc từ chối yêu cầu đổi bác sĩ chính, và viết bàn giao khi bác sĩ cũ đã nghỉ.", Sensitive: true},
	{Node: ClosuresDecide, Module: ModulePatients, Label: "Duyệt đóng đợt điều trị sớm", Description: "Duyệt hoặc từ chối đóng đợt điều trị khi mất liên lạc, người bệnh tự dừng không ký cam kết, hoặc bác sĩ ngừng điều trị.", Sensitive: true},
	{Node: TreatmentConsentsRecord, Module: ModulePatients, Label: "Ghi đồng ý điều trị", Description: "Ghi nhận tại quầy quyết định của người bệnh về lộ trình điều trị."},
	{Node: TreatmentConsentsDecide, Module: ModulePatients, Label: "Quyết định thay người bệnh không thể tự quyết", Description: "Đồng ý hoặc từ chối điều trị thay cho người bệnh không thể tự quyết và không có người đại diện.", Sensitive: true},
	{Node: AppointmentsManage, Module: ModuleAppointments, Label: "Quản lý lịch hẹn", Description: "Đặt, đổi, hủy lịch khám và buổi tập, và gọi điện cho người bệnh."},
	{Node: AppointmentsStaffAssign, Module: ModuleAppointments, Label: "Phân công nhân viên", Description: "Chọn bác sĩ chính đầu tiên, đề nghị đổi bác sĩ chính, và xếp hoặc đổi kỹ thuật viên."},
	{Node: AppointmentsCoversAssign, Module: ModuleAppointments, Label: "Xếp bác sĩ khám thay", Description: "Xem mọi lịch khám và phân công bác sĩ khác khám thay."},
	{Node: GuidelinesView, Module: ModuleGuidelines, Label: "Xem hướng dẫn chuyên môn", Description: "Đăng nhập Prelude Studio và xem hướng dẫn chuyên môn, kể cả bản nháp chưa ban hành."},
	{Node: GuidelinesImport, Module: ModuleGuidelines, Label: "Nhập hướng dẫn chuyên môn", Description: "Thêm hướng dẫn chuyên môn, tải lên tệp PDF và văn bản trích xuất, và hủy bản nháp."},
	{Node: GuidelinesEdit, Module: ModuleGuidelines, Label: "Sửa hướng dẫn chuyên môn", Description: "Sửa văn bản trích xuất và thông tin của hướng dẫn chuyên môn."},
	{Node: GuidelinesReview, Module: ModuleGuidelines, Label: "Duyệt hướng dẫn chuyên môn", Description: "Xác nhận nội dung trích xuất khớp với tài liệu gốc."},
	{Node: GuidelinesPublish, Module: ModuleGuidelines, Label: "Ban hành hướng dẫn chuyên môn", Description: "Đưa bản sửa đổi đã duyệt vào tìm kiếm hoặc quay lại bản cũ.", Sensitive: true},
	{Node: GuidelinesArchive, Module: ModuleGuidelines, Label: "Lưu trữ hướng dẫn chuyên môn", Description: "Gỡ hướng dẫn chuyên môn đã ban hành khỏi tìm kiếm.", Sensitive: true},
	{Node: GuidelinesAsk, Module: ModuleGuidelines, Label: "Hỏi hướng dẫn chuyên môn", Description: "Tìm kiếm hướng dẫn chuyên môn đã ban hành và nhận câu trả lời có trích dẫn."},
	{Node: DataBreachesReport, Module: ModuleDataBreaches, Label: "Báo cáo lộ dữ liệu", Description: "Báo cáo sự cố lộ dữ liệu cá nhân."},
	{Node: DataBreachesManage, Module: ModuleDataBreaches, Label: "Xử lý lộ dữ liệu", Description: "Xem các vụ lộ dữ liệu đã báo cáo và ghi nhận hướng xử lý.", Sensitive: true},
	{Node: DataBreachesConclude, Module: ModuleDataBreaches, Label: "Kết luận lộ dữ liệu", Description: "Theo dõi các vụ lộ dữ liệu đã báo cáo và kết luận mức độ nghiêm trọng.", Sensitive: true},
	{Node: IncidentsReport, Module: ModuleIncidents, Label: "Lập phiếu sự cố", Description: "Ghi sự cố chuyên môn và xem phiếu do mình lập."},
	{Node: IncidentsHandle, Module: ModuleIncidents, Label: "Tiếp nhận sự cố", Description: "Trưởng khoa xem mọi phiếu sự cố, xếp mức và ghi cách phòng ngừa.", Sensitive: true},
	{Node: OutagesManage, Module: ModuleOutages, Label: "Quản lý sự cố mất kết nối", Description: "Ghi nhận lúc mất mạng, mất điện, đối chiếu giấy nhập bù và đóng sự cố.", Sensitive: true},
	{Node: AuditLogsView, Module: ModuleAuditLogs, Label: "Xem nhật ký hoạt động", Description: "Đọc nhật ký hoạt động chỉ ghi thêm.", Sensitive: true},
	{Node: ComplaintsReceive, Module: ModuleComplaints, Label: "Nhận khiếu nại", Description: "Ghi khiếu nại nhận tại quầy hoặc qua điện thoại và báo đã nhận."},
	{Node: ComplaintsManage, Module: ModuleComplaints, Label: "Theo dõi khiếu nại", Description: "Theo dõi hạn của mọi khiếu nại và trả lời khiếu nại hành chính.", Sensitive: true},
	{Node: ComplaintsClinicalAnswer, Module: ModuleComplaints, Label: "Trả lời khiếu nại chuyên môn", Description: "Dành cho Trưởng khoa: đọc và trả lời khiếu nại chuyên môn. Người có quyền này không thấy khiếu nại về Trưởng khoa.", Sensitive: true},
	{Node: ComplaintsHeadAnswer, Module: ModuleComplaints, Label: "Trả lời khiếu nại về Trưởng khoa", Description: "Dành cho người duyệt thứ hai: đọc và trả lời khiếu nại về Trưởng khoa.", Sensitive: true},
	{Node: DataRequestsReceive, Module: ModuleDataRequests, Label: "Nhận yêu cầu về dữ liệu", Description: "Kiểm giấy tờ, ghi yêu cầu nhận tại quầy và xử lý phần hành chính."},
	{Node: DataRequestsManage, Module: ModuleDataRequests, Label: "Theo dõi yêu cầu về dữ liệu", Description: "Theo dõi hạn của mọi yêu cầu, xử lý phần tài khoản và xóa tệp. Không đọc được phần chuyên môn.", Sensitive: true},
	{Node: DataRequestsClinicalAnswer, Module: ModuleDataRequests, Label: "Trả lời yêu cầu dữ liệu chuyên môn", Description: "Dành cho Trưởng khoa: đọc và trả lời yêu cầu chuyên môn của người bệnh không có bác sĩ chính.", Sensitive: true},
}

var modules = []struct {
	key   Module
	label string
}{
	{ModuleAccounts, "Quản trị tài khoản"},
	{ModuleRoles, "Quản trị vai trò"},
	{ModuleClinic, "Thiết lập phòng khám"},
	{ModulePatients, "Quản lý người bệnh"},
	{ModuleAppointments, "Lịch hẹn và phân công nhân viên"},
	{ModuleGuidelines, "Thư viện hướng dẫn chuyên môn"},
	{ModuleDataBreaches, "Lộ dữ liệu"},
	{ModuleIncidents, "Sự cố chuyên môn"},
	{ModuleOutages, "Mất kết nối và nhập bù"},
	{ModuleAuditLogs, "Nhật ký hoạt động"},
	{ModuleComplaints, "Khiếu nại"},
	{ModuleDataRequests, "Yêu cầu về dữ liệu"},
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
	// lentBy is the account that lent the role through a head delegation, or 0 for the account's own grants.
	lentBy int64
}

type Decision struct {
	Permission     Permission `json:"node"`
	Allowed        bool       `json:"allowed"`
	MatchedPattern *Pattern   `json:"matched_pattern"`
	Source         *Source    `json:"source"`
	ExpiresAt      *time.Time `json:"expires_at"`
	lentBy         int64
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
		lentBy:         winner.lentBy,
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
