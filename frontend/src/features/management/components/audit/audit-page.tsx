import { useQuery } from "@tanstack/react-query"
import { createColumnHelper } from "@tanstack/react-table"
import { HistoryIcon, ShieldCheckIcon, UsersIcon } from "lucide-react"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { describeNode, formatDateTime } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { UserAvatar } from "@/components/user-avatar"
import type { DataTableView } from "../data-table/data-table"
import type { DataTableFeatures } from "../data-table/features"
import type { AuditEntry, PermissionCatalog } from "../../types"

const ACTION_LABELS: Partial<Record<string, string>> = {
  "role.created": "Tạo vai trò",
  "role.updated": "Cập nhật vai trò",
  "role.deleted": "Xóa vai trò",
  "role.permission_set": "Cập nhật quyền vai trò",
  "role.permission_removed": "Xóa quyền vai trò",
  "role.parent_attached": "Thêm vai trò kế thừa",
  "role.parent_detached": "Xóa vai trò kế thừa",
  "account.registered": "Đăng ký",
  "account.created": "Tạo tài khoản",
  "account.activation_sent": "Gửi lại email kích hoạt",
  "account.activated": "Kích hoạt tài khoản",
  "account.password_link_sent": "Gửi đường dẫn đặt lại mật khẩu",
  "account.password_reset": "Đặt lại mật khẩu",
  "account.email_change_requested": "Yêu cầu đổi email đăng nhập",
  "account.email_changed": "Đổi email đăng nhập",
  "auth.session_unlocked": "Mở khóa màn hình",
  "account.password_changed": "Đổi mật khẩu",
  "caregiver.invited": "Tạo mã mời người nhà",
  "account.renamed": "Sửa họ tên người dùng",
  "terms.published": "Công bố điều khoản sử dụng",
  "terms.accepted": "Đồng ý điều khoản sử dụng",
  "account.warned": "Nhắc vì vi phạm điều khoản",
  "account.locked": "Khóa tài khoản vì vi phạm",
  "account.unlocked": "Mở lại tài khoản bị khóa",
  "account.work_locked": "Khóa phần làm việc",
  "account.work_unlocked": "Mở khóa phần làm việc",
  "account.practice_registered": "Lưu đăng ký hành nghề",
  "account.practice_completed": "Ghi hoàn tất đăng ký hành nghề",
  "practice_report.sent": "Ghi đã báo Sở Y tế",
  "practice_registrations.exported": "Tải danh sách hành nghề",
  "account.email_verified": "Xác minh email",
  "account.permission_set": "Cập nhật quyền người dùng",
  "account.permission_removed": "Xóa quyền người dùng",
  "account.role_assigned": "Gán vai trò",
  "account.role_removed": "Xóa vai trò",
  "head_delegation.created": "Ủy quyền trưởng khoa",
  "head_delegation.revoked": "Thu hồi ủy quyền trưởng khoa",
  "head_delegation.expired": "Hết hạn ủy quyền trưởng khoa",
  "clinic.changed": "Đổi thông tin phòng khám",
  "shift.added": "Thêm ca nháp",
  "shift.changed": "Đổi giờ ca làm việc",
  "shift.confirmed": "Chốt ca làm việc",
  "shift.no_conflict": "Xác nhận ca không trùng giờ",
  "shift.cancelled": "Bỏ ca làm việc",
  "availability.added": "Gửi giờ rảnh",
  "availability.removed": "Rút lại giờ rảnh",
  "opening_hours.changed": "Đổi giờ mở cửa",
  "clinic_closure.added": "Thêm ngày nghỉ",
  "clinic_closure.removed": "Xóa ngày nghỉ",
  "auth.session_created": "Đăng nhập",
  "auth.login_failed": "Đăng nhập thất bại",
  "auth.login_blocked": "Chặn đăng nhập",
  "profile.updated": "Cập nhật hồ sơ",
  "profile.avatar_updated": "Đổi ảnh đại diện",
  "profile.avatar_removed": "Xóa ảnh đại diện",
}

const VIEWS: Array<DataTableView> = [
  { id: "all", label: "Tất cả", icon: HistoryIcon, columnFilters: [] },
  {
    id: "roles",
    label: "Vai trò",
    icon: ShieldCheckIcon,
    columnFilters: [{ id: "target_type", value: "role" }],
  },
  {
    id: "users",
    label: "Người dùng",
    icon: UsersIcon,
    columnFilters: [{ id: "target_type", value: "account" }],
  },
]

type Lookup = {
  catalog: PermissionCatalog | undefined
  roleNames: Map<number, string>
}

/** One line on what changed, from the entry's metadata. */
function describeChange(entry: AuditEntry, { catalog, roleNames }: Lookup) {
  const { metadata } = entry
  const parts: Array<string> = []
  if (entry.acting_for) parts.push(`Thay ${entry.acting_for.full_name}`)
  const roleName = (id: unknown) =>
    typeof id === "number" ? (roleNames.get(id) ?? `#${id}`) : null

  if (typeof metadata.node === "string") {
    parts.push(describeNode(metadata.node, catalog))
  }
  if (typeof metadata.allowed === "boolean") {
    parts.push(metadata.allowed ? "Cho phép" : "Từ chối")
  }
  const role = roleName(metadata.role_id) ?? roleName(metadata.parent_role_id)
  if (role) parts.push(role)
  if (Array.isArray(metadata.changed)) {
    parts.push(metadata.changed.join(", ").replaceAll("_", " "))
  }
  if (typeof metadata.expires_at === "string") {
    parts.push(`đến ${formatDateTime(new Date(metadata.expires_at))}`)
  }

  return parts.join(" · ")
}

/** The changed account or role; empty for entries about neither, such as sign-ins. */
function targetLabel(entry: AuditEntry) {
  if (entry.entity_type !== "role" && entry.entity_type !== "account") return ""
  return entry.target ?? `#${entry.entity_id}`
}

const helper = createColumnHelper<DataTableFeatures, AuditEntry>()

function auditColumns(lookup: Lookup) {
  return helper.columns([
    helper.accessor("occurred_at", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Thời gian" />
      ),
      cell: ({ getValue }) => (
        <span className="whitespace-nowrap tabular-nums">
          {formatDateTime(new Date(getValue()))}
        </span>
      ),
      sortFn: "datetime",
      enableGlobalFilter: false,
      meta: { label: "Thời gian" },
    }),
    helper.accessor((entry) => entry.actor?.full_name ?? "", {
      id: "actor",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Người thực hiện" />
      ),
      cell: ({ row: { original } }) =>
        original.actor ? (
          <div className="flex items-center gap-2">
            <UserAvatar id={original.actor.id} className="size-6" />
            <span className="truncate">{original.actor.full_name}</span>
          </div>
        ) : (
          <span className="text-muted-foreground">Tài khoản đã xóa</span>
        ),
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Người thực hiện" },
    }),
    helper.accessor((entry) => ACTION_LABELS[entry.action] ?? entry.action, {
      id: "action",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Hành động" />
      ),
      cell: ({ getValue }) => <span className="font-medium">{getValue()}</span>,
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Hành động" },
    }),
    helper.accessor(targetLabel, {
      id: "target",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Đối tượng" />
      ),
      cell: ({ row: { original }, getValue }) => {
        if (!getValue()) {
          return <span className="text-muted-foreground">—</span>
        }
        const isRole = original.entity_type === "role"
        const Icon = isRole ? ShieldCheckIcon : UsersIcon
        return (
          <span
            className={
              original.target
                ? "inline-flex items-center gap-1.5"
                : "inline-flex items-center gap-1.5 text-muted-foreground"
            }
          >
            <Icon
              aria-label={isRole ? "Vai trò" : "Người dùng"}
              className="size-4 shrink-0 text-muted-foreground"
            />
            {getValue()}
          </span>
        )
      },
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Đối tượng" },
    }),
    helper.accessor((entry) => entry.entity_type ?? "", {
      id: "target_type",
      header: () => null,
      cell: () => null,
      filterFn: "equalsString",
      enableHiding: false,
      enableSorting: false,
      enableGlobalFilter: false,
      meta: { className: "hidden" },
    }),
    helper.accessor((entry) => describeChange(entry, lookup), {
      id: "details",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Chi tiết" />
      ),
      cell: ({ getValue }) =>
        getValue() ? (
          <span className="inline-block max-w-md truncate align-middle text-muted-foreground">
            {getValue()}
          </span>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
      enableSorting: false,
      filterFn: "includesText",
      meta: { label: "Chi tiết", className: "hidden lg:table-cell" },
    }),
  ])
}

const getEntryId = (entry: AuditEntry) => entry.id

export function AuditPage() {
  const log = useQuery(managementQueries.auditLogs())
  // Only to name roles and permissions; the log still reads without them...
  const { data: catalog } = useQuery({
    ...managementQueries.catalog(),
    retry: false,
  })
  const { data: roles = [] } = useQuery({
    ...managementQueries.roles(),
    retry: false,
  })

  if (log.isPending) return <TableSkeleton />

  if (log.isError) {
    return (
      <QueryError
        error={log.error}
        forbidden="Tài khoản của bạn không có quyền xem nhật ký hoạt động."
        fallback="Không thể tải nhật ký hoạt động. Thử tải lại trang."
      />
    )
  }

  const { logs, limit } = log.data
  const roleNames = new Map(roles.map((role) => [role.id, role.label]))

  return (
    <>
      <DataTable
        columns={auditColumns({ catalog, roleNames })}
        data={logs}
        getRowId={getEntryId}
        views={VIEWS}
        searchPlaceholder="Tìm theo người, hành động hoặc đối tượng"
        emptyMessage="Chưa có thay đổi nào."
      />
      {logs.length >= limit && (
        <p className="border-t px-4 py-3 text-sm text-muted-foreground">
          Đang hiển thị {limit} thay đổi gần nhất.
        </p>
      )}
    </>
  )
}
