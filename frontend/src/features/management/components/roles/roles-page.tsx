import { useQuery } from "@tanstack/react-query"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { CreateRoleDialog } from "./create-role-dialog"
import { roleColumns } from "./role-columns"
import type { Role } from "../../types"

const getRoleId = (role: Role) => String(role.id)

export function RolesPage() {
  const roles = useQuery(managementQueries.roles())

  if (roles.isPending) return <TableSkeleton />

  if (roles.isError) {
    return (
      <QueryError
        error={roles.error}
        forbidden="Your account isn't allowed to view roles."
        fallback="Couldn't load roles. Try reloading the page."
      />
    )
  }

  return (
    <DataTable
      columns={roleColumns(roles.data)}
      data={roles.data}
      getRowId={getRoleId}
      searchPlaceholder="Search by name or key"
      emptyMessage="No roles yet."
      toolbar={() => <CreateRoleDialog />}
    />
  )
}
