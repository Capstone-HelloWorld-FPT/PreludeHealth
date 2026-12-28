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
      <DataTableColumnHeader column={column} title="Số quyết định" />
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
    meta: { label: "Số quyết định" },
  }),
  helper.accessor("title", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Tiêu đề" />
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
    meta: { label: "Tiêu đề" },
  }),
  helper.accessor((guideline) => KIND_LABELS[guideline.kind], {
    id: "kind",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Loại" />
    ),
    sortFn: "text",
    meta: { label: "Loại", className: "hidden lg:table-cell" },
  }),
  helper.accessor("effective_on", {
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Ngày hiệu lực" />
    ),
    cell: ({ getValue }) => (
      <span className="whitespace-nowrap">
        {formatDate(new Date(`${getValue()}T00:00`))}
      </span>
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Ngày hiệu lực" },
  }),
  helper.accessor((guideline) => VALIDITY_LABELS[guideline.validity], {
    id: "validity",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Hiệu lực" />
    ),
    cell: ({ getValue, row }) => (
      <Badge
        variant={row.original.validity === "in_force" ? "secondary" : "outline"}
      >
        {getValue()}
      </Badge>
    ),
    sortFn: "text",
    meta: { label: "Hiệu lực" },
  }),
  helper.accessor((guideline) => guideline.draft?.status ?? "", {
    id: "review",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Duyệt" />
    ),
    cell: ({ row: { original } }) => {
      const draft = original.draft
      if (!draft) return <span className="text-muted-foreground">—</span>
      if (draft.status === "in_review") {
        return <Badge>Chờ duyệt</Badge>
      }
      if (draft.status === "approved") {
        return (
          <Badge variant="secondary">
            {draft.publishing ? "Đang ban hành…" : "Sẵn sàng ban hành"}
          </Badge>
        )
      }
      return (
        <span className="text-xs whitespace-nowrap text-muted-foreground tabular-nums">
          {draft.has_review_note
            ? "Yêu cầu chỉnh sửa"
            : `Bản nháp Studio (${draft.approved}/${draft.blocks})`}
        </span>
      )
    },
    enableGlobalFilter: false,
    meta: { label: "Duyệt" },
  }),
  helper.accessor((guideline) => (guideline.published ? "Đã ban hành" : "—"), {
    id: "published",
    header: ({ column }) => (
      <DataTableColumnHeader column={column} title="Tra cứu" />
    ),
    sortFn: "text",
    enableGlobalFilter: false,
    meta: { label: "Tra cứu" },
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
        forbidden="Tài khoản của bạn không có quyền xem hướng dẫn chuyên môn."
        fallback="Không thể tải hướng dẫn chuyên môn. Thử tải lại trang."
      />
    )
  }

  const queued = guidelines.data.filter(isQueued)
  const visible = tab === "queue" ? queued : guidelines.data

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div
          className="flex gap-2"
          role="tablist"
          aria-label="Chế độ xem hướng dẫn chuyên môn"
        >
          <Button
            size="sm"
            variant={tab === "queue" ? "default" : "outline"}
            onClick={() => setTab("queue")}
          >
            Chờ duyệt ({queued.length})
          </Button>
          <Button
            size="sm"
            variant={tab === "library" ? "default" : "outline"}
            onClick={() => setTab("library")}
          >
            Tất cả hướng dẫn ({guidelines.data.length})
          </Button>
        </div>
        <p className="text-xs text-muted-foreground">
          Tạo quyết định và chỉnh bản nháp trong Prelude Studio. Dùng trang này
          để duyệt, yêu cầu chỉnh sửa và ban hành.
        </p>
      </div>

      <DataTable
        columns={columns}
        data={visible}
        getRowId={getGuidelineId}
        searchPlaceholder="Tìm theo số hiệu hoặc tiêu đề"
        emptyMessage={
          tab === "queue"
            ? "Không có bản sửa đổi nào chờ duyệt hoặc ban hành."
            : "Chưa có hướng dẫn chuyên môn nào. Hãy thêm quyết định trong Prelude Studio."
        }
      />
    </div>
  )
}
