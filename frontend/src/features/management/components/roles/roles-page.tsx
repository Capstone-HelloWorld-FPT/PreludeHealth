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
        forbidden="Tài khoản của bạn không có quyền xem vai trò."
        fallback="Không thể tải vai trò. Thử tải lại trang."
      />
    )
  }

  return (
    <DataTable
      columns={roleColumns(roles.data)}
      data={roles.data}
      getRowId={getRoleId}
      searchPlaceholder="Tìm theo tên hoặc mã"
      emptyMessage="Chưa có vai trò nào."
      toolbar={() => <CreateRoleDialog />}
    />
  )
}
