import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { createColumnHelper } from "@tanstack/react-table"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"

import { managementQueries } from "../../api/management"
import { DataTable } from "../data-table/data-table"
import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { KIND_LABELS, VALIDITY_LABELS } from "./labels"
import type { DataTableFeatures } from "../data-table/features"
import type { Guideline } from "../../types"

type Tab = "queue" | "library"

const helper = createColumnHelper<DataTableFeatures, Guideline>()

const columns = helper.columns([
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
      <DataTableColumnHeader column={column} title="Validity" />
    ),
    cell: ({ getValue, row }) => (
      <Badge
        variant={row.original.validity === "in_force" ? "secondary" : "outline"}
      >
        {getValue()}
      </Badge>
    ),
    sortFn: "text",
    meta: { label: "Validity" },
  }),
  helper.accessor((guideline) => guideline.draft?.status ?? "", {
    id: "review",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Review" />
    ),
    cell: ({ row: { original } }) => {
      const draft = original.draft
      if (!draft) return <span className="text-muted-foreground">—</span>
      if (draft.status === "in_review") {
        return <Badge>Waiting for approval</Badge>
      }
      if (draft.status === "approved") {
        return (
          <Badge variant="secondary">
            {draft.publishing ? "Publishing…" : "Ready to publish"}
          </Badge>
        )
      }
      return (
        <span className="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
          {draft.has_review_note
            ? "Changes requested"
            : `Studio draft (${draft.approved}/${draft.blocks})`}
        </span>
      )
    },
    enableGlobalFilter: false,
    meta: { label: "Review" },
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
])

const getGuidelineId = (guideline: Guideline) => String(guideline.id)

const isQueued = (guideline: Guideline) =>
  guideline.draft?.status === "in_review" ||
  guideline.draft?.status === "approved"

export function GuidelinesPage() {
  const guidelines = useQuery(managementQueries.guidelines())
  const [tab, setTab] = useState<Tab>("queue")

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

  const queued = guidelines.data.filter(isQueued)
  const visible = tab === "queue" ? queued : guidelines.data

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex gap-2" role="tablist" aria-label="Guideline views">
          <Button
            size="sm"
            variant={tab === "queue" ? "default" : "outline"}
            onClick={() => setTab("queue")}
          >
            Review queue ({queued.length})
          </Button>
          <Button
            size="sm"
            variant={tab === "library" ? "default" : "outline"}
            onClick={() => setTab("library")}
          >
            All guidelines ({guidelines.data.length})
          </Button>
        </div>
        <p className="text-xs text-muted-foreground">
          Create decrees and edit drafts in Prelude Studio. Use this dashboard
          to approve, request changes, and publish.
        </p>
      </div>

      <DataTable
        columns={columns}
        data={visible}
        getRowId={getGuidelineId}
        searchPlaceholder="Search by number or title"
        emptyMessage={
          tab === "queue"
            ? "No revisions waiting for review or publishing."
            : "No guidelines yet. Add decrees in Prelude Studio."
        }
      />
    </div>
  )
}
