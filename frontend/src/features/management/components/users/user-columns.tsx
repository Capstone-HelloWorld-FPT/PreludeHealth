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

export type AccountStatus = "verified" | "pending"

export const STATUS_LABELS: Record<AccountStatus, string> = {
  verified: "Verified",
  pending: "Awaiting email verification",
}

const MAX_ROLE_BADGES = 2

const SUPER_ADMIN = "Super admin"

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
        aria-label="Select all on this page"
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
            aria-label={`Select ${row.original.full_name}`}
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
      <DataTableColumnHeader column={column} title="User" />
    ),
    cell: ({ row }) => (
      <div className="flex items-center gap-2.5">
        <UserAvatar id={row.original.id} />
        <span className="font-medium">{row.original.full_name}</span>
      </div>
    ),
    sortFn: "text",
    enableHiding: false,
    meta: { label: "User" },
  }),
  helper.accessor((user) => user.email ?? user.phone ?? "", {
    id: "email",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Email" />
    ),
    sortFn: "text",
    meta: { label: "Email", className: "hidden lg:table-cell" },
  }),
  helper.accessor("created_at", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Joined" />
    ),
    cell: ({ getValue }) => (
      <span className="tabular-nums">{formatDate(new Date(getValue()))}</span>
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Joined", className: "hidden xl:table-cell" },
  }),
  helper.accessor(
    (user) =>
      [
        ...(user.is_super_admin ? [SUPER_ADMIN] : []),
        ...user.roles.map((role) => role.display_name),
      ].join(", "),
    {
      id: "roles",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Roles" />
      ),
      cell: ({ row }) => <RoleBadges user={row.original} />,
      sortFn: "text",
      filterFn: "presence",
      meta: { label: "Roles" },
    }
  ),
  helper.accessor(
    (user): AccountStatus => (user.email_verified ? "verified" : "pending"),
    {
      id: "status",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Status" />
      ),
      cell: ({ getValue }) => (
        <Badge variant={getValue() === "verified" ? "default" : "secondary"}>
          {STATUS_LABELS[getValue()]}
        </Badge>
      ),
      sortFn: "text",
      filterFn: "equalsString",
      enableGlobalFilter: false,
      meta: { label: "Status" },
    }
  ),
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
      <Badge title="Set by SUPER_ADMINS on the server">
        <CrownIcon aria-hidden />
        {SUPER_ADMIN}
      </Badge>
    )
  }

  if (user.roles.length === 0) {
    return <span className="text-muted-foreground">No roles</span>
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
          {role.display_name}
        </Badge>
      ))}
      {hidden > 0 && (
        <span
          className="text-xs text-muted-foreground"
          title={user.roles
            .slice(MAX_ROLE_BADGES)
            .map((role) => role.display_name)
            .join(", ")}
        >
          +{hidden}
        </span>
      )}
    </div>
  )
}
