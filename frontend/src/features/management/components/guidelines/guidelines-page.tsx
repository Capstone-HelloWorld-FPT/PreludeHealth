import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { PlusIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { GuidelineDialog } from "./guideline-dialog"
import { GuidelineRowMenu } from "./guideline-row-menu"
import { KIND_LABELS, VALIDITY_LABELS } from "./labels"
import type { DataTableFeatures } from "../data-table/features"
import type { Guideline } from "../../types"

const helper = createColumnHelper<DataTableFeatures, Guideline>()

const columns = (guidelines: Array<Guideline>) =>
  helper.columns([
    helper.accessor("document_number", {
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Decree" />
      ),
      cell: ({ getValue, row }) => (
        <Link
          to="/management/guidelines/$guidelineId"
          params={{ guidelineId: row.original.id }}
          className="font-medium whitespace-nowrap underline-offset-4 hover:underline"
        >
          {getValue()}
        </Link>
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
          variant={
            row.original.validity === "in_force" ? "secondary" : "outline"
          }
        >
          {getValue()}
        </Badge>
      ),
      sortFn: "text",
      meta: { label: "Status" },
    }),
    helper.accessor((guideline) => guideline.draft?.approved ?? -1, {
      id: "draft",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Draft" />
      ),
      cell: ({ row: { original } }) =>
        original.draft ? (
          <span className="whitespace-nowrap tabular-nums">
            {original.draft.status === "approved"
              ? "Ready to publish"
              : `${original.draft.approved}/${original.draft.blocks} approved`}
          </span>
        ) : (
          <span className="text-muted-foreground">—</span>
        ),
      enableGlobalFilter: false,
      meta: { label: "Draft" },
    }),
    helper.accessor((guideline) => (guideline.published ? "Published" : "—"), {
      id: "published",
      header: ({ column }) => (
        <DataTableColumnHeader column={column} title="Search" />
      ),
      sortFn: "text",
      enableGlobalFilter: false,
      meta: { label: "Search" },
    }),
    helper.display({
      id: "actions",
      cell: ({ row }) => (
        <GuidelineRowMenu guideline={row.original} guidelines={guidelines} />
      ),
      meta: { className: "w-10" },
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
      columns={columns(guidelines.data)}
      data={guidelines.data}
      getRowId={getGuidelineId}
      searchPlaceholder="Search by number or title"
      emptyMessage="No guidelines yet."
      toolbar={() => <AddGuideline guidelines={guidelines.data} />}
    />
  )
}

function AddGuideline({ guidelines }: { guidelines: Array<Guideline> }) {
  const [open, setOpen] = useState(false)

  return (
    <>
      <Button size="sm" onClick={() => setOpen(true)}>
        <PlusIcon aria-hidden />
        Add guideline
      </Button>
      <GuidelineDialog
        guidelines={guidelines}
        open={open}
        onOpenChange={setOpen}
      />
    </>
  )
}
