import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon, FileTextIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Badge } from "@/components/ui/badge"
import { cn } from "@/lib/utils"

import { managementQueries } from "../../api/management"
import { formatDate, formatDateTime } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { KIND_LABELS, REVISION_LABELS, VALIDITY_LABELS } from "./labels"
import { OutlineReview } from "./outline-review"
import { RevisionActions } from "./revision-actions"
import type { GuidelineRevision } from "../../types"

export function GuidelinePage({ guidelineId }: { guidelineId: number }) {
  const details = useQuery(managementQueries.guideline(guidelineId))
  const [selectedId, setSelectedId] = useState<number | null>(null)

  if (details.isPending) return <TableSkeleton />

  if (details.isError) {
    return (
      <QueryError
        error={details.error}
        forbidden="Tài khoản của bạn không có quyền xem hướng dẫn chuyên môn."
        fallback="Không thể tải hướng dẫn chuyên môn này. Có thể mục đã bị xóa."
      />
    )
  }

  const { guideline, revisions } = details.data
  const selected =
    revisions.find((revision) => revision.id === selectedId) ?? revisions.at(0)

  return (
    <div className="mx-auto flex w-full max-w-5xl flex-col gap-6 p-4 md:p-6">
      <header className="space-y-2">
        <Link
          to="/management/guidelines"
          className="inline-flex items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeftIcon aria-hidden className="size-4" />
          Danh sách chờ duyệt
        </Link>
        <h2 className="text-xl font-semibold text-balance">
          {guideline.title}
        </h2>
        <p className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
          <span className="font-medium text-foreground">
            {guideline.document_number}
          </span>
          <span>·</span>
          <span>{KIND_LABELS[guideline.kind]}</span>
          <span>·</span>
          <span>
            Hiệu lực {formatDate(new Date(`${guideline.effective_on}T00:00`))}
          </span>
          <Badge variant="outline">{VALIDITY_LABELS[guideline.validity]}</Badge>
        </p>
      </header>

      {selected ? (
        <>
          {revisions.length > 1 && (
            <RevisionList
              revisions={revisions}
              selectedId={selected.id}
              onSelect={setSelectedId}
            />
          )}
          <RevisionActions
            key={selected.id}
            revision={selected}
            documentNumber={guideline.document_number}
          />
          <OutlineReview
            revisionId={selected.id}
            fileId={selected.guideline_file_id}
          />
        </>
      ) : (
        <EmptyState
          icon={FileTextIcon}
          title="Chưa có bản nào được gửi"
          description="Hãy trích xuất và kiểm tra PDF của hướng dẫn chuyên môn này trong Prelude Studio, rồi gửi để duyệt."
        />
      )}
    </div>
  )
}

function RevisionList({
  revisions,
  selectedId,
  onSelect,
}: {
  revisions: Array<GuidelineRevision>
  selectedId: number
  onSelect: (id: number) => void
}) {
  return (
    <div className="flex flex-wrap gap-2" role="group" aria-label="Bản sửa đổi">
      {revisions.map((revision) => (
        <button
          key={revision.id}
          type="button"
          aria-pressed={revision.id === selectedId}
          onClick={() => onSelect(revision.id)}
          className={cn(
            "rounded-2xl border px-3 py-2 text-left text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/30",
            revision.id === selectedId && "border-primary bg-muted"
          )}
        >
          <span className="font-medium">Phiên bản {revision.number}</span> ·{" "}
          {REVISION_LABELS[revision.status]}
          <span className="block text-xs text-muted-foreground">
            {formatDateTime(
              new Date(
                revision.published_at ??
                  revision.submitted_at ??
                  revision.created_at
              )
            )}
          </span>
        </button>
      ))}
    </div>
  )
}
