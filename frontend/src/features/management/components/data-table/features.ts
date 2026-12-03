import {
  columnFilteringFeature,
  columnVisibilityFeature,
  constructFilterFn,
  createFilteredRowModel,
  createPaginatedRowModel,
  createSortedRowModel,
  filterFn_equalsString,
  filterFn_includesString,
  globalFilteringFeature,
  rowPaginationFeature,
  rowSelectionFeature,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_basic,
  sortFn_datetime,
  sortFn_text,
  tableFeatures,
} from "@tanstack/react-table"

export type DataTableColumnMeta = {
  label?: string
  className?: string
}

// Search ignores accents, so "nguyen" finds "Nguyễn"...
const foldAccents = (value: unknown) =>
  String(value ?? "")
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .replace(/đ/g, "d")

const includesText = constructFilterFn({
  ...filterFn_includesString,
  resolveFilterValue: foldAccents,
  resolveDataValue: foldAccents,
})

/** Filter value "some" keeps rows whose value is non-empty, "none" keeps empty ones. */
const presence = constructFilterFn({
  filter: (value: unknown, wanted: "some" | "none") =>
    (String(value ?? "") !== "") === (wanted === "some"),
})

const columnMeta: DataTableColumnMeta = {}

export const features = tableFeatures({
  columnFilteringFeature,
  globalFilteringFeature,
  filteredRowModel: createFilteredRowModel(),
  filterFns: {
    includesText,
    equalsString: filterFn_equalsString,
    presence,
  },
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: {
    alphanumeric: sortFn_alphanumeric,
    basic: sortFn_basic,
    text: sortFn_text,
    datetime: sortFn_datetime,
  },
  rowPaginationFeature,
  paginatedRowModel: createPaginatedRowModel(),
  columnVisibilityFeature,
  rowSelectionFeature,
  columnMeta,
})

export type DataTableFeatures = typeof features
