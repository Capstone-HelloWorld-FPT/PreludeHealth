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
      <DataTableColumnHeader column={column} title="Permission" />
    ),
    cell: ({ getValue }) => <span className="font-medium">{getValue()}</span>,
    sortFn: "text",
    enableHiding: false,
    meta: { label: "Permission" },
  }),
  helper.accessor("node", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Key" />
    ),
    cell: ({ getValue }) => (
      <code className="text-[0.8125rem] text-muted-foreground">
        {getValue()}
      </code>
    ),
    sortFn: "text",
    meta: { label: "Key" },
  }),
  helper.accessor("module", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Module" />
    ),
    cell: ({ row }) => (
      <Badge variant="outline">{row.original.module_label}</Badge>
    ),
    sortFn: "text",
    filterFn: "equalsString",
    enableGlobalFilter: false,
    meta: { label: "Module" },
  }),
  helper.accessor("description", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Description" />
    ),
    cell: ({ getValue }) => (
      <span className="inline-block max-w-md truncate align-middle text-muted-foreground">
        {getValue()}
      </span>
    ),
    enableSorting: false,
    meta: { label: "Description", className: "hidden lg:table-cell" },
  }),
  helper.accessor((row) => (row.sensitive ? "sensitive" : ""), {
    id: "sensitive",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Sensitivity" />
    ),
    cell: ({ row }) =>
      row.original.sensitive ? (
        <Badge variant="destructive">Sensitive</Badge>
      ) : (
        <Badge variant="secondary">Standard</Badge>
      ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Sensitivity" },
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
    { id: "all", label: "All", icon: LayersIcon, columnFilters: [] },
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
        forbidden="Your account isn't allowed to view the permission catalog."
        fallback="Couldn't load the permission catalog. Try reloading the page."
      />
    )
  }

  return (
    <DataTable
      columns={columns}
      data={catalogRows(catalog.data)}
      getRowId={getNode}
      views={moduleViews(catalog.data)}
      searchPlaceholder="Search by name or key"
      emptyMessage="No matching permissions."
    />
  )
}
