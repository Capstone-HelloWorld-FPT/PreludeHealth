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
  "role.created": "Created role",
  "role.updated": "Updated role",
  "role.deleted": "Deleted role",
  "role.permission_set": "Set role permission",
  "role.permission_removed": "Removed role permission",
  "role.parent_attached": "Added parent role",
  "role.parent_detached": "Removed parent role",
  "account.registered": "Registered",
  "account.email_verified": "Verified email",
  "account.permission_set": "Set user permission",
  "account.permission_removed": "Removed user permission",
  "account.role_assigned": "Assigned role",
  "account.role_removed": "Removed role",
  "auth.session_created": "Signed in",
  "auth.login_failed": "Failed to sign in",
  "auth.login_blocked": "Sign-in blocked",
  "profile.updated": "Updated profile",
  "profile.avatar_updated": "Changed photo",
  "profile.avatar_removed": "Removed photo",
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
  if (Array.isArray(metadata.changed)) {
    parts.push(metadata.changed.join(", ").replaceAll("_", " "))
  }
  if (typeof metadata.expires_at === "string") {
    parts.push(`until ${formatDateTime(new Date(metadata.expires_at))}`)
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
    helper.accessor((entry) => ACTION_LABELS[entry.action] ?? entry.action, {
      id: "action",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Action" />
      ),
      cell: ({ getValue }) => <span className="font-medium">{getValue()}</span>,
      sortFn: "text",
      filterFn: "includesText",
      meta: { label: "Action" },
    }),
    helper.accessor(targetLabel, {
      id: "target",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Target" />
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
              aria-label={isRole ? "Role" : "User"}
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
        forbidden="Your account isn't allowed to view the audit log."
        fallback="Couldn't load the audit log. Try reloading the page."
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
        searchPlaceholder="Search by person, action or target"
        emptyMessage="No changes yet."
      />
      {logs.length >= limit && (
        <p className="border-t px-4 py-3 text-sm text-muted-foreground">
          Showing the {limit} most recent changes.
        </p>
      )}
    </>
  )
}
