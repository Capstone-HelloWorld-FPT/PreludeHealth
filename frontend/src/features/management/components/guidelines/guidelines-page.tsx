import { useQuery } from "@tanstack/react-query"
import { createColumnHelper } from "@tanstack/react-table"

import { Badge } from "@/components/ui/badge"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { CreateGuidelineDialog } from "./create-guideline-dialog"
import type { DataTableFeatures } from "../data-table/features"
import type { Guideline, GuidelineKind, GuidelineValidity } from "../../types"

const KIND_LABELS: Record<GuidelineKind, string> = {
  treatment: "Diagnosis and treatment",
  procedure: "Technical procedures",
}

const VALIDITY_LABELS: Record<GuidelineValidity, string> = {
  in_force: "In force",
  upcoming: "Not yet in force",
  replaced: "Replaced",
}

const helper = createColumnHelper<DataTableFeatures, Guideline>()

const columns = helper.columns([
  helper.accessor("document_number", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Decree" />
    ),
    cell: ({ getValue }) => (
      <span className="font-medium whitespace-nowrap">{getValue()}</span>
    ),
    sortFn: "text",
    enableHiding: false,
    meta: { label: "Decree" },
  }),
  helper.accessor("title", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Title" />
    ),
    cell: ({ getValue }) => (
      <span
        className="inline-block max-w-md truncate align-middle"
        title={getValue()}
      >
        {getValue()}
      </span>
    ),
    sortFn: "text",
    meta: { label: "Title" },
  }),
  helper.accessor((guideline) => KIND_LABELS[guideline.kind], {
    id: "kind",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Type" />
    ),
    sortFn: "text",
    meta: { label: "Type", className: "hidden lg:table-cell" },
  }),
  helper.accessor("effective_on", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Effective on" />
    ),
    cell: ({ getValue }) => (
      <span className="whitespace-nowrap">
        {formatDate(new Date(`${getValue()}T00:00`))}
      </span>
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Effective on" },
  }),
  helper.accessor((guideline) => VALIDITY_LABELS[guideline.validity], {
    id: "validity",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Status" />
    ),
    cell: ({ getValue, row }) => (
      <Badge
        variant={row.original.validity === "in_force" ? "secondary" : "outline"}
      >
        {getValue()}
      </Badge>
    ),
    sortFn: "text",
    meta: { label: "Status" },
  }),
])

const getGuidelineId = (guideline: Guideline) => String(guideline.id)

export function GuidelinesPage() {
  const guidelines = useQuery(managementQueries.guidelines())

  if (guidelines.isPending) return <TableSkeleton />

  if (guidelines.isError) {
    return (
      <QueryError
        error={guidelines.error}
        forbidden="Your account isn't allowed to view guidelines."
        fallback="Couldn't load guidelines. Try reloading the page."
      />
    )
  }

  return (
    <DataTable
      columns={columns}
      data={guidelines.data}
      getRowId={getGuidelineId}
      searchPlaceholder="Search by number or title"
      emptyMessage="No guidelines yet."
      toolbar={() => <CreateGuidelineDialog guidelines={guidelines.data} />}
    />
  )
}
