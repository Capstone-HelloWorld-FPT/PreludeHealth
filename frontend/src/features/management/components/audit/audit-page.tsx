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
import type { AuditAction, AuditEntry, PermissionCatalog } from "../../types"

const ACTION_LABELS: Record<AuditAction, string> = {
  "role.created": "Created role",
  "role.updated": "Updated role",
  "role.deleted": "Deleted role",
  "role.permission.upserted": "Set role permission",
  "role.permission.deleted": "Removed role permission",
  "role.parent.attached": "Added parent role",
  "role.parent.detached": "Removed parent role",
  "account.permission.upserted": "Set user permission",
  "account.permission.deleted": "Removed user permission",
  "account.role.assigned": "Assigned role",
  "account.role.removed": "Removed role",
}

const VIEWS: Array<DataTableView> = [
  { id: "all", label: "All", icon: HistoryIcon, columnFilters: [] },
  {
    id: "roles",
    label: "Roles",
    icon: ShieldCheckIcon,
    columnFilters: [{ id: "target_type", value: "role" }],
  },
  {
    id: "users",
    label: "Users",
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
  const roleName = (id: unknown) =>
    typeof id === "number" ? (roleNames.get(id) ?? `#${id}`) : null

  if (typeof metadata.node === "string") {
    parts.push(describeNode(metadata.node, catalog))
  }
  if (typeof metadata.allowed === "boolean") {
    parts.push(metadata.allowed ? "Allow" : "Deny")
  }
  const role = roleName(metadata.role_id) ?? roleName(metadata.parent_role_id)
  if (role) parts.push(role)
  if (typeof metadata.display_name === "string") {
    parts.push(metadata.display_name)
  }
  if (typeof metadata.weight === "number") {
    parts.push(`Priority ${metadata.weight}`)
  }
  if (typeof metadata.expires_at === "string") {
    parts.push(`until ${formatDateTime(new Date(metadata.expires_at))}`)
  }

  return parts.join(" · ")
}

const helper = createColumnHelper<DataTableFeatures, AuditEntry>()

function auditColumns(lookup: Lookup) {
  return helper.columns([
    helper.accessor("created_at", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Time" />
      ),
      cell: ({ getValue }) => (
        <span className="whitespace-nowrap tabular-nums">
          {formatDateTime(new Date(getValue()))}
        </span>
      ),
      sortFn: "datetime",
      enableGlobalFilter: false,
      meta: { label: "Time" },
    }),
    helper.accessor((entry) => entry.actor?.full_name ?? "", {
      id: "actor",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="By" />
      ),
      cell: ({ row: { original } }) =>
        original.actor ? (
          <div className="flex items-center gap-2">
            <UserAvatar id={original.actor.id} className="size-6" />
            <span className="truncate">{original.actor.full_name}</span>
          </div>
        ) : (
          <span className="text-muted-foreground">Deleted account</span>
        ),
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "By" },
    }),
    helper.accessor((entry) => ACTION_LABELS[entry.action], {
      id: "action",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Action" />
      ),
      cell: ({ getValue }) => <span className="font-medium">{getValue()}</span>,
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Action" },
    }),
    helper.accessor((entry) => entry.target.label ?? `#${entry.target.id}`, {
      id: "target",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Target" />
      ),
      cell: ({ row: { original }, getValue }) => {
        const Icon =
          original.target.type === "role" ? ShieldCheckIcon : UsersIcon
        return (
          <span
            className={
              original.target.label
                ? "inline-flex items-center gap-1.5"
                : "inline-flex items-center gap-1.5 text-muted-foreground"
            }
          >
            <Icon
              aria-label={original.target.type === "role" ? "Role" : "User"}
              className="size-4 shrink-0 text-muted-foreground"
            />
            {getValue()}
          </span>
        )
      },
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Target" },
    }),
    helper.accessor((entry) => entry.target.type, {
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
        <DataTableColumnHeader column={column} title="Details" />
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
      meta: { label: "Details", className: "hidden lg:table-cell" },
    }),
  ])
}

const getEntryId = (entry: AuditEntry) => String(entry.id)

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
        forbidden="Your account isn't allowed to view the audit log."
        fallback="Couldn't load the audit log. Try reloading the page."
      />
    )
  }

  const { entries, limit } = log.data
  const roleNames = new Map(roles.map((role) => [role.id, role.display_name]))

  return (
    <>
      <DataTable
        columns={auditColumns({ catalog, roleNames })}
        data={entries}
        getRowId={getEntryId}
        views={VIEWS}
        searchPlaceholder="Search by person, action or target"
        emptyMessage="No changes yet."
      />
      {entries.length >= limit && (
        <p className="border-t px-4 py-3 text-sm text-muted-foreground">
          Showing the {limit} most recent changes.
        </p>
      )}
    </>
  )
}
