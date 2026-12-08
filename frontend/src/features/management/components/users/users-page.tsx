import { useQuery } from "@tanstack/react-query"
import {
  CopyIcon,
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
import { STATUS_LABELS, userColumns } from "./user-columns"
import type { DataTableView } from "../data-table/data-table"
import type { AccountStatus } from "./user-columns"
import type { ManagedUser } from "../../types"

const VIEWS: Array<DataTableView> = [
  { id: "all", label: "All", icon: UsersIcon, columnFilters: [] },
  {
    id: "staff",
    label: "With roles",
    icon: ShieldCheckIcon,
    columnFilters: [{ id: "roles", value: "some" }],
  },
  {
    id: "members",
    label: "Without roles",
    icon: UserRoundIcon,
    columnFilters: [{ id: "roles", value: "none" }],
  },
]

const STATUSES = Object.keys(STATUS_LABELS) as Array<AccountStatus>

const getUserId = (user: ManagedUser) => String(user.id)

export function UsersPage() {
  const users = useQuery(managementQueries.users())

  if (users.isPending) return <TableSkeleton />

  if (users.isError) {
    return (
      <QueryError
        error={users.error}
        forbidden="Your account isn't allowed to view users."
        fallback="Couldn't load users. Try reloading the page."
      />
    )
  }

  return (
    <DataTable
      columns={userColumns}
      data={users.data}
      getRowId={getUserId}
      views={VIEWS}
      searchPlaceholder="Search by name or email"
      emptyMessage="No matching users."
      toolbar={(table) => {
        const status = table.getColumn("status")
        return (
          <>
            {users.isRefetching && <Spinner aria-label="Refreshing" />}
            <NativeSelect
              size="sm"
              aria-label="Filter by status"
              value={String(status?.getFilterValue() ?? "")}
              onChange={(event) =>
                status?.setFilterValue(event.target.value || undefined)
              }
            >
              <NativeSelectOption value="">All statuses</NativeSelectOption>
              {STATUSES.map((value) => (
                <NativeSelectOption key={value} value={value}>
                  {STATUS_LABELS[value]}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </>
        )
      }}
      selectionActions={(table) => {
        const emails = table
          .getFilteredSelectedRowModel()
          .rows.flatMap((row) => row.original.email ?? [])
        return (
          <Button
            variant="outline"
            size="sm"
            onClick={() =>
              void navigator.clipboard
                .writeText(emails.join(", "))
                .then(() =>
                  toast.success(
                    `Copied ${emails.length} ${emails.length === 1 ? "email" : "emails"}`
                  )
                )
            }
          >
            <CopyIcon aria-hidden />
            Copy emails
          </Button>
        )
      }}
    />
  )
}
