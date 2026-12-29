import { useState } from "react"
import type { ReactNode } from "react"
import { useTable } from "@tanstack/react-table"
import type {
  ColumnDef,
  ColumnFiltersState,
  ColumnVisibilityState,
  ReactTable,
  RowData,
  RowSelectionState,
  SortingState,
} from "@tanstack/react-table"
import { InboxIcon, SearchIcon } from "lucide-react"
import type { LucideIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  InputGroup,
  InputGroupAddon,
  InputGroupInput,
} from "@/components/ui/input-group"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"

import { DataTablePagination } from "./data-table-pagination"
import { DataTableViewOptions } from "./data-table-view-options"
import { features } from "./features"
import type { DataTableFeatures } from "./features"

/** A preset of column filters shown as a tab above the table. */
export type DataTableView = {
  id: string
  label: string
  icon?: LucideIcon
  columnFilters: ColumnFiltersState
}

type Table<TData extends RowData> = ReactTable<DataTableFeatures, TData>

export function DataTable<TData extends RowData>({
  columns,
  data,
  getRowId,
  views = [],
  searchPlaceholder = "Tìm kiếm",
  emptyMessage = "Không có kết quả.",
  toolbar,
  selectionActions,
}: {
  columns: Array<ColumnDef<DataTableFeatures, TData>>
  data: Array<TData>
  getRowId: (row: TData) => string
  views?: Array<DataTableView>
  searchPlaceholder?: string
  emptyMessage?: ReactNode
  /** Extra controls at the end of the toolbar, such as filters or a create button. */
  toolbar?: (table: Table<TData>) => ReactNode
  selectionActions?: (table: Table<TData>) => ReactNode
}) {
  const [sorting, setSorting] = useState<SortingState>([])
  const [columnFilters, setColumnFilters] = useState<ColumnFiltersState>([])
  const [columnVisibility, setColumnVisibility] =
    useState<ColumnVisibilityState>({})
  const [rowSelection, setRowSelection] = useState<RowSelectionState>({})
  const [globalFilter, setGlobalFilter] = useState("")

  const table = useTable({
    features,
    data,
    columns,
    getRowId,
    globalFilterFn: "includesText",
    initialState: { pagination: { pageIndex: 0, pageSize: 20 } },
    onSortingChange: setSorting,
    onColumnFiltersChange: setColumnFilters,
    onColumnVisibilityChange: setColumnVisibility,
    onRowSelectionChange: setRowSelection,
    onGlobalFilterChange: setGlobalFilter,
    state: {
      sorting,
      columnFilters,
      columnVisibility,
      rowSelection,
      globalFilter,
    },
  })

  const rows = table.getRowModel().rows
  const hasSelection = table.getFilteredSelectedRowModel().rows.length > 0
  const visibleColumns = table.getVisibleLeafColumns().length

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <div className="flex min-h-12 flex-wrap items-center gap-x-4 gap-y-2 border-b px-3 py-2">
        {views.length > 0 && (
          <ViewTabs
            views={views}
            columnFilters={columnFilters}
            onSelect={setColumnFilters}
          />
        )}

        <div className="flex flex-wrap items-center gap-2 xl:ml-auto">
          {hasSelection && selectionActions?.(table)}
          <InputGroup className="h-7 w-44 lg:w-64">
            <InputGroupAddon>
              <SearchIcon aria-hidden />
            </InputGroupAddon>
            <InputGroupInput
              type="search"
              aria-label={searchPlaceholder}
              placeholder={searchPlaceholder}
              value={globalFilter}
              onChange={(event) => table.setGlobalFilter(event.target.value)}
            />
          </InputGroup>
          <DataTableViewOptions table={table} />
          {toolbar?.(table)}
        </div>
      </div>

      <Table variant="flush">
        <TableHeader>
          {table.getHeaderGroups().map((headerGroup) => (
            <TableRow key={headerGroup.id}>
              {headerGroup.headers.map((header) => (
                <TableHead
                  key={header.id}
                  className={header.column.columnDef.meta?.className}
                >
                  {header.isPlaceholder ? null : (
                    <table.FlexRender header={header} />
                  )}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {rows.length ? (
            rows.map((row) => (
              <TableRow
                key={row.id}
                data-state={row.getIsSelected() ? "selected" : undefined}
              >
                {row.getVisibleCells().map((cell) => (
                  <TableCell
                    key={cell.id}
                    className={cell.column.columnDef.meta?.className}
                  >
                    <table.FlexRender cell={cell} />
                  </TableCell>
                ))}
              </TableRow>
            ))
          ) : (
            <TableRow>
              <TableCell colSpan={visibleColumns} className="whitespace-normal">
                <EmptyState icon={InboxIcon} title={emptyMessage} />
              </TableCell>
            </TableRow>
          )}
        </TableBody>
      </Table>

      <div className="mt-auto">
        <DataTablePagination table={table} />
      </div>
    </div>
  )
}

/**
 * Views own only the columns they filter, so other filters (such as a status
 * select in the toolbar) survive switching between views.
 */
function ViewTabs({
  views,
  columnFilters,
  onSelect,
}: {
  views: Array<DataTableView>
  columnFilters: ColumnFiltersState
  onSelect: (filters: ColumnFiltersState) => void
}) {
  const owned = new Set(
    views.flatMap((view) => view.columnFilters.map(({ id }) => id))
  )
  const ownedFilters = columnFilters.filter(({ id }) => owned.has(id))
  const otherFilters = columnFilters.filter(({ id }) => !owned.has(id))

  return (
    <div className="flex max-w-full flex-wrap items-center gap-1">
      {views.map(({ id, label, icon: Icon, columnFilters: filters }) => {
        const active = sameFilters(ownedFilters, filters)
        return (
          <Button
            key={id}
            variant={active ? "outline" : "action"}
            size="sm"
            aria-pressed={active}
            onClick={() => onSelect([...otherFilters, ...filters])}
          >
            {Icon && <Icon aria-hidden />}
            {label}
          </Button>
        )
      })}
    </div>
  )
}

function sameFilters(a: ColumnFiltersState, b: ColumnFiltersState) {
  return (
    a.length === b.length &&
    a.every(({ id, value }) =>
      b.some((filter) => filter.id === id && filter.value === value)
    )
  )
}
