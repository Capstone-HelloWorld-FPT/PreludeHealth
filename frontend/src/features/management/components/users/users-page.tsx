import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import {
  CopyIcon,
  PlusIcon,
  ShieldCheckIcon,
  UserRoundIcon,
  UsersIcon,
} from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { Spinner } from "@/components/ui/spinner"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { PracticeReports } from "./practice-reports"
import { StaffDialog } from "./staff-dialog"
import { STATUS_LABELS, userColumns } from "./user-columns"
import type { DataTableView } from "../data-table/data-table"
import type { AccountStatus } from "./user-columns"
import type { ManagedUser } from "../../types"

const VIEWS: Array<DataTableView> = [
  { id: "all", label: "Tất cả", icon: UsersIcon, columnFilters: [] },
  {
    id: "staff",
    label: "Có vai trò",
    icon: ShieldCheckIcon,
    columnFilters: [{ id: "roles", value: "some" }],
  },
  {
    id: "members",
    label: "Chưa có vai trò",
    icon: UserRoundIcon,
    columnFilters: [{ id: "roles", value: "none" }],
  },
]

const STATUSES = Object.keys(STATUS_LABELS) as Array<AccountStatus>

const getUserId = (user: ManagedUser) => String(user.id)

function AddStaff() {
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button size="sm" onClick={() => setOpen(true)}>
        <PlusIcon aria-hidden />
        Thêm nhân viên
      </Button>
      <StaffDialog open={open} onOpenChange={setOpen} />
    </>
  )
}

export function UsersPage() {
  const users = useQuery(managementQueries.users())

  if (users.isPending) return <TableSkeleton />

  if (users.isError) {
    return (
      <QueryError
        error={users.error}
        forbidden="Tài khoản của bạn không có quyền xem người dùng."
        fallback="Không thể tải danh sách người dùng. Thử tải lại trang."
      />
    )
  }

  return (
    <>
      <PracticeReports />
      <DataTable
        columns={userColumns}
        data={users.data}
        getRowId={getUserId}
        views={VIEWS}
        searchPlaceholder="Tìm theo tên hoặc email"
        emptyMessage="Không có người dùng phù hợp."
        toolbar={(table) => {
          const status = table.getColumn("status")
          return (
            <>
              {users.isRefetching && <Spinner aria-label="Đang làm mới" />}
              <NativeSelect
                size="sm"
                aria-label="Lọc theo trạng thái"
                value={String(status?.getFilterValue() ?? "")}
                onChange={(event) =>
                  status?.setFilterValue(event.target.value || undefined)
                }
              >
                <NativeSelectOption value="">Mọi trạng thái</NativeSelectOption>
                {STATUSES.map((value) => (
                  <NativeSelectOption key={value} value={value}>
                    {STATUS_LABELS[value]}
                  </NativeSelectOption>
                ))}
              </NativeSelect>
              <AddStaff />
            </>
          )
        }}
        selectionActions={(table) => {
          const emails = table
            .getFilteredSelectedRowModel()
            .rows.flatMap((row) => row.original.email)
          return (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                void navigator.clipboard
                  .writeText(emails.join(", "))
                  .then(() =>
                    toast.success(`Đã sao chép ${emails.length} email`)
                  )
              }
            >
              <CopyIcon aria-hidden />
              Sao chép email
            </Button>
          )
        }}
      />
    </>
  )
}
