import { Link } from "@tanstack/react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { MoreHorizontalIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

import { DataTableColumnHeader } from "../data-table/data-table-column-header"
import { formatDate } from "../shared/format"
import { STATUS_LABELS, fileSize } from "./labels"
import type { DataTableFeatures } from "../data-table/features"
import type { DocumentStatus, PdfDocument } from "../../types"

const STATUS_VARIANTS = {
  uploaded: "outline",
  processing: "secondary",
  ready: "default",
  failed: "destructive",
} as const satisfies Record<DocumentStatus, string>

const helper = createColumnHelper<DataTableFeatures, PdfDocument>()

export const documentColumns = helper.columns([
  helper.accessor("original_name", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="File" />
    ),
    cell: ({ row }) => (
      <Link
        to="/management/documents"
        search={{ document: row.original.id }}
        className="font-medium underline-offset-4 hover:underline"
      >
        {row.original.original_name}
      </Link>
    ),
    sortFn: "text",
    enableHiding: false,
    meta: { label: "File" },
  }),
  helper.accessor("pages_done", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Pages read" />
    ),
    cell: ({ row }) => (
      <span className="tabular-nums">
        {row.original.pages_done} / {row.original.page_count}
      </span>
    ),
    sortFn: "basic",
    enableGlobalFilter: false,
    meta: { label: "Pages read" },
  }),
  helper.accessor("size_bytes", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Size" />
    ),
    cell: ({ getValue }) => fileSize(getValue()),
    sortFn: "basic",
    enableGlobalFilter: false,
    meta: { label: "Size", className: "hidden lg:table-cell" },
  }),
  helper.accessor("created_at", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Uploaded" />
    ),
    cell: ({ getValue }) => (
      <span className="tabular-nums">{formatDate(new Date(getValue()))}</span>
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Uploaded", className: "hidden xl:table-cell" },
  }),
  helper.accessor("status", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Status" />
    ),
    cell: ({ getValue }) => (
      <Badge variant={STATUS_VARIANTS[getValue()]}>
        {STATUS_LABELS[getValue()]}
      </Badge>
    ),
    sortFn: "text",
    filterFn: "equalsString",
    enableGlobalFilter: false,
    meta: { label: "Status" },
  }),
  helper.display({
    id: "actions",
    cell: ({ row }) => <DocumentRowMenu document={row.original} />,
    meta: { className: "w-10" },
  }),
])

function DocumentRowMenu({ document }: { document: PdfDocument }) {
  return (
    <DropdownMenu>
      <DropdownMenuTrigger render={<Button variant="action" size="icon-sm" />}>
        <span className="sr-only">Actions for {document.original_name}</span>
        <MoreHorizontalIcon aria-hidden />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-48">
        <DropdownMenuItem
          render={
            <Link
              to="/management/documents"
              search={{ document: document.id }}
            />
          }
        >
          Metadata & processing
        </DropdownMenuItem>
        {document.pages_done > 0 && (
          <DropdownMenuItem
            render={
              <Link
                to="/management/documents/$documentId/review"
                params={{ documentId: document.id }}
                search={{ page: document.from_page ?? 1 }}
              />
            }
          >
            Review
          </DropdownMenuItem>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
