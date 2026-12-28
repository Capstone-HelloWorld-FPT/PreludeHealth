import { useQuery } from "@tanstack/react-query"
import { createColumnHelper } from "@tanstack/react-table"
import { LayersIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { QueryError, TableSkeleton } from "../shared/query-state"
import type { DataTableView } from "../data-table/data-table"
import type { DataTableFeatures } from "../data-table/features"
import type { PermissionCatalog, PermissionDefinition } from "../../types"

type CatalogRow = PermissionDefinition & { module_label: string }

const helper = createColumnHelper<DataTableFeatures, CatalogRow>()

const columns = helper.columns([
  helper.accessor("label", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Quyền" />
    ),
    cell: ({ getValue }) => <span className="font-medium">{getValue()}</span>,
    sortFn: "text",
    enableHiding: false,
    meta: { label: "Quyền" },
  }),
  helper.accessor("node", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Mã" />
    ),
    cell: ({ getValue }) => (
      <code className="text-[0.8125rem] text-muted-foreground">
        {getValue()}
      </code>
    ),
    sortFn: "text",
    meta: { label: "Mã" },
  }),
  helper.accessor("module", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Nhóm" />
    ),
    cell: ({ row }) => (
      <Badge variant="outline">{row.original.module_label}</Badge>
    ),
    sortFn: "text",
    filterFn: "equalsString",
    enableGlobalFilter: false,
    meta: { label: "Nhóm" },
  }),
  helper.accessor("description", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Mô tả" />
    ),
    cell: ({ getValue }) => (
      <span className="inline-block max-w-md truncate align-middle text-muted-foreground">
        {getValue()}
      </span>
    ),
    enableSorting: false,
    meta: { label: "Mô tả", className: "hidden lg:table-cell" },
  }),
  helper.accessor((row) => (row.sensitive ? "sensitive" : ""), {
    id: "sensitive",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Mức độ" />
    ),
    cell: ({ row }) =>
      row.original.sensitive ? (
        <Badge variant="destructive">Nhạy cảm</Badge>
      ) : (
        <Badge variant="secondary">Tiêu chuẩn</Badge>
      ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Mức độ" },
  }),
])

const getNode = (row: CatalogRow) => row.node

function catalogRows(catalog: PermissionCatalog): Array<CatalogRow> {
  return catalog.modules.flatMap((module) =>
    module.permissions.map((permission) => ({
      ...permission,
      module_label: module.label,
    }))
  )
}

function moduleViews(catalog: PermissionCatalog): Array<DataTableView> {
  return [
    { id: "all", label: "Tất cả", icon: LayersIcon, columnFilters: [] },
    ...catalog.modules.map((module) => ({
      id: module.key,
      label: module.label,
      columnFilters: [{ id: "module", value: module.key }],
    })),
  ]
}

export function CatalogPage() {
  const catalog = useQuery(managementQueries.catalog())

  if (catalog.isPending) return <TableSkeleton />

  if (catalog.isError) {
    return (
      <QueryError
        error={catalog.error}
        forbidden="Tài khoản của bạn không có quyền xem danh mục quyền."
        fallback="Không thể tải danh mục quyền. Thử tải lại trang."
      />
    )
  }

  return (
    <DataTable
      columns={columns}
      data={catalogRows(catalog.data)}
      getRowId={getNode}
      views={moduleViews(catalog.data)}
      searchPlaceholder="Tìm theo tên hoặc mã"
      emptyMessage="Không có quyền phù hợp."
    />
  )
}
