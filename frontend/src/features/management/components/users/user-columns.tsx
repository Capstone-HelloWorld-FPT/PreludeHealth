import { Subscribe, createColumnHelper } from "@tanstack/react-table"

import { CrownIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Checkbox } from "@/components/ui/checkbox"

import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { UserAvatar } from "@/components/user-avatar"
import { UserRowMenu } from "./user-row-menu"
import type { DataTableFeatures } from "../data-table/features"
import type { ManagedUser } from "../../types"

export type AccountStatus =
  "verified" | "pending" | "invited" | "locked" | "suspended"

export const STATUS_LABELS: Record<AccountStatus, string> = {
  verified: "Đã xác minh",
  pending: "Chờ xác minh email",
  invited: "Chờ kích hoạt",
  locked: "Đã khóa làm việc",
  suspended: "Đã khóa vì vi phạm",
}

const MAX_ROLE_BADGES = 2

const SUPER_ADMIN = "Quản trị viên cấp cao"

function statusOf(user: ManagedUser): AccountStatus {
  if (user.status === "suspended") return "suspended"
  if (user.is_work_locked) return "locked"
  if (user.is_awaiting_activation) return "invited"
  return user.email_verified_at ? "verified" : "pending"
}

const helper = createColumnHelper<DataTableFeatures, ManagedUser>()

export const userColumns = helper.columns([
  helper.display({
    id: "select",
    header: ({ table }) => (
      <Checkbox
        checked={table.getIsAllPageRowsSelected()}
        indeterminate={
          table.getIsSomePageRowsSelected() && !table.getIsAllPageRowsSelected()
        }
        onCheckedChange={(value) => table.toggleAllPageRowsSelected(!!value)}
        aria-label="Chọn tất cả trên trang này"
      />
    ),
    cell: ({ row }) => (
      <Subscribe
        source={row.table.atoms.rowSelection}
        selector={(selection) => selection[row.id]}
      >
        {(selected) => (
          <Checkbox
            checked={!!selected}
            onCheckedChange={(value) => row.toggleSelected(!!value)}
            aria-label={`Chọn ${row.original.full_name}`}
          />
        )}
      </Subscribe>
    ),
    enableSorting: false,
    enableHiding: false,
    meta: { className: "w-10" },
  }),
  helper.accessor("full_name", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Người dùng" />
    ),
    cell: ({ row }) => (
      <div className="flex items-center gap-2.5">
        <UserAvatar id={row.original.id} />
        <span className="font-medium">{row.original.full_name}</span>
      </div>
    ),
    sortFn: "text",
    enableHiding: false,
    meta: { label: "Người dùng" },
  }),
  helper.accessor((user) => user.email, {
    id: "email",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Email" />
    ),
    sortFn: "text",
    meta: { label: "Email", className: "hidden lg:table-cell" },
  }),
  helper.accessor("created_at", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Ngày tham gia" />
    ),
    cell: ({ getValue }) => (
      <span className="tabular-nums">{formatDate(new Date(getValue()))}</span>
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Ngày tham gia", className: "hidden xl:table-cell" },
  }),
  helper.accessor(
    (user) =>
      [
        ...(user.is_super_admin ? [SUPER_ADMIN] : []),
        ...user.roles.map((role) => role.label),
      ].join(", "),
    {
      id: "roles",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Vai trò" />
      ),
      cell: ({ row }) => <RoleBadges user={row.original} />,
      sortFn: "text",
      filterFn: "presence",
      meta: { label: "Vai trò" },
    }
  ),
  helper.accessor(statusOf, {
    id: "status",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Trạng thái" />
    ),
    cell: ({ getValue }) => (
      <Badge variant={getValue() === "verified" ? "default" : "secondary"}>
        {STATUS_LABELS[getValue()]}
      </Badge>
    ),
    sortFn: "text",
    filterFn: "equalsString",
    enableGlobalFilter: false,
    meta: { label: "Trạng thái" },
  }),
  helper.display({
    id: "actions",
    cell: ({ row }) => <UserRowMenu user={row.original} />,
    meta: { className: "w-10" },
  }),
])

function RoleBadges({ user }: { user: ManagedUser }) {
  // Roles don't matter for a super admin, who already holds every permission...
  if (user.is_super_admin) {
    return (
      <Badge title="Thiết lập qua SUPER_ADMINS trên máy chủ">
        <CrownIcon aria-hidden />
        {SUPER_ADMIN}
      </Badge>
    )
  }

  if (user.roles.length === 0) {
    return <span className="text-muted-foreground">Chưa có vai trò</span>
  }

  const shown = user.roles.slice(0, MAX_ROLE_BADGES)
  const hidden = user.roles.length - shown.length

  return (
    <div className="flex items-center gap-1">
      {shown.map((role, index) => (
        <Badge
          key={role.id}
          variant={index === 0 ? "secondary" : "outline"}
          className={index === 0 ? "bg-cite-wash text-cite" : undefined}
          title={role.name}
        >
          {role.label}
        </Badge>
      ))}
      {hidden > 0 && (
        <span
          className="text-xs text-muted-foreground"
          title={user.roles
            .slice(MAX_ROLE_BADGES)
            .map((role) => role.label)
            .join(", ")}
        >
          +{hidden}
        </span>
      )}
    </div>
  )
}
