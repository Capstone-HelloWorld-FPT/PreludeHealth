import { useState } from "react"
import type { ReactNode } from "react"
import { Link } from "@tanstack/react-router"
import { cn } from "cn"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Spinner } from "@/components/ui/spinner"

import { processDocument } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { formatDateTime } from "../shared/format"
import { SheetBody, SheetSection } from "../shared/section"
import { fileSize, rangeText, statusText, unreadPages } from "./labels"
import type { PageRange, PdfDocument } from "../../types"

/** What an uploaded PDF is, and the form that has its pages read. */
export function DocumentSheet({
  document,
  onClose,
}: {
  /** The sheet is closed without one. */
  document: PdfDocument | undefined
  onClose: () => void
}) {
  // Keeps the last PDF on screen while the sheet slides out...
  const [shown, setShown] = useState(document)
  if (document && document !== shown) setShown(document)

  return (
    <Sheet open={!!document} onOpenChange={(open) => !open && onClose()}>
      <SheetContent className="w-full gap-0 data-[side=right]:sm:max-w-lg">
        {shown && (
          <>
            <SheetHeader className="border-b pr-14">
              <SheetTitle className="break-words">
                {shown.original_name}
              </SheetTitle>
              <SheetDescription>{statusText(shown)}</SheetDescription>
            </SheetHeader>
            <SheetBody>
              <Details document={shown} />
              <Pages
                // Suggests other pages once a run has ended...
                key={`${shown.id}-${shown.status}`}
                document={shown}
              />
            </SheetBody>
          </>
        )}
      </SheetContent>
    </Sheet>
  )
}

function Details({ document }: { document: PdfDocument }) {
  const createdAt = document.pdf_created_at
  const details = [
    ["Số trang", String(document.page_count)],
    ["Dung lượng", fileSize(document.size_bytes)],
    ["Tiêu đề", document.pdf_title],
    ["Tác giả", document.pdf_author],
    ["Tạo bằng", document.pdf_creator],
    ["Ngày tạo PDF", createdAt && formatDateTime(new Date(createdAt))],
    ["Ngày tải lên", formatDateTime(new Date(document.created_at))],
  ]

  return (
    <SheetSection title="Thông tin tệp">
      <dl className="grid grid-cols-[auto_1fr] gap-x-6 gap-y-2 text-sm">
        {details.map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="min-w-0 break-words">{value || "—"}</dd>
          </div>
        ))}
      </dl>
    </SheetSection>
  )
}

function Pages({ document }: { document: PdfDocument }) {
  const { id, status, error, pages_read, page_count } = document
  const unread = unreadPages(document)
  const requested = {
    from: document.from_page ?? 1,
    to: document.to_page ?? page_count,
  }
  const [range, setRange] = useState(() =>
    toFields(status === "failed" || unread.length === 0 ? requested : unread[0])
  )

  return (
    <SheetSection
      title="Trang"
      description={`Đã đọc ${document.pages_done}/${page_count} trang sang Markdown`}
    >
      {/* The ranges below say the same in words... */}
      <div
        aria-hidden
        className="relative h-3 overflow-hidden rounded-full bg-muted"
      >
        {status === "processing" && (
          <Segment
            range={requested}
            last={page_count}
            className="animate-pulse bg-primary/30"
          />
        )}
        {pages_read.map((read) => (
          <Segment
            key={read.from}
            range={read}
            last={page_count}
            className="bg-primary"
          />
        ))}
      </div>

      {pages_read.length > 0 && (
        <RangeList label="Đã đọc" hint="Chọn một khoảng để duyệt.">
          {pages_read.map((read) => (
            <Button
              key={read.from}
              variant="secondary"
              size="xs"
              nativeButton={false}
              render={
                <Link
                  to="/management/documents/$documentId/review"
                  params={{ documentId: id }}
                  search={{ page: read.from }}
                />
              }
            >
              {rangeText(read)}
            </Button>
          ))}
        </RangeList>
      )}

      {unread.length > 0 && (
        <RangeList label="Chưa đọc" hint="Chọn một khoảng để điền số trang.">
          {unread.map((missing) => (
            <Button
              key={missing.from}
              variant="outline"
              size="xs"
              disabled={status === "processing"}
              onClick={() => setRange(toFields(missing))}
            >
              {rangeText(missing)}
            </Button>
          ))}
        </RangeList>
      )}

      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {status === "processing" ? (
        <p className="flex items-center gap-2 text-sm" role="status">
          <Spinner aria-hidden />
          Đang đọc trang {rangeText(requested)} theo từng lô, có thể mất đến một
          ngày. Bạn có thể đóng khung này.
        </p>
      ) : (
        unread.length > 0 && (
          <ProcessForm document={document} range={range} onChange={setRange} />
        )
      )}
    </SheetSection>
  )
}

function Segment({
  range: { from, to },
  last,
  className,
}: {
  range: PageRange
  last: number
  className: string
}) {
  return (
    <span
      className={cn("absolute inset-y-0 min-w-0.5", className)}
      style={{
        left: `${((from - 1) / last) * 100}%`,
        width: `${((to - from + 1) / last) * 100}%`,
      }}
    />
  )
}

function RangeList({
  label,
  hint,
  children,
}: {
  label: string
  hint: string
  children: ReactNode
}) {
  return (
    <div role="group" aria-label={label} className="space-y-1.5">
      <p className="text-xs text-muted-foreground">
        <span className="font-medium text-foreground">{label}.</span> {hint}
      </p>
      <div className="flex max-h-32 flex-wrap gap-1.5 overflow-y-auto">
        {children}
      </div>
    </div>
  )
}

/** The range as typed, which may not be valid yet. */
type RangeFields = { from: string; to: string }

const toFields = ({ from, to }: PageRange): RangeFields => ({
  from: String(from),
  to: String(to),
})

function ProcessForm({
  document: { id, page_count: last, status },
  range: fields,
  onChange,
}: {
  document: PdfDocument
  range: RangeFields
  onChange: (range: RangeFields) => void
}) {
  const process = useManagementMutation({
    mutationFn: (range: PageRange) => processDocument(id, range),
    success: "Đã bắt đầu xử lý",
  })

  const range = { from: Number(fields.from), to: Number(fields.to) }
  const valid =
    Number.isInteger(range.from) &&
    Number.isInteger(range.to) &&
    range.from >= 1 &&
    range.from <= range.to &&
    range.to <= last

  return (
    <form
      className="space-y-2"
      onSubmit={(event) => {
        event.preventDefault()
        if (valid) process.mutate(range)
      }}
    >
      <div className="flex flex-wrap items-end gap-3">
        <label className="space-y-1 text-sm">
          <span className="block">Từ trang</span>
          <Input
            type="number"
            className="w-24"
            min={1}
            max={last}
            value={fields.from}
            aria-invalid={!valid}
            onChange={(event) =>
              onChange({ ...fields, from: event.target.value })
            }
          />
        </label>
        <label className="space-y-1 text-sm">
          <span className="block">Đến trang</span>
          <Input
            type="number"
            className="w-24"
            min={1}
            max={last}
            value={fields.to}
            aria-invalid={!valid}
            onChange={(event) =>
              onChange({ ...fields, to: event.target.value })
            }
          />
        </label>
        <Button type="submit" disabled={!valid || process.isPending}>
          {status === "failed" ? "Thử lại" : "Xử lý"}
        </Button>
      </div>
      <p className="text-sm text-muted-foreground">
        {valid
          ? "Các trang đã đọc sẽ được bỏ qua."
          : `Chọn khoảng trang từ 1 đến ${last}, trang đầu nhỏ hơn hoặc bằng trang cuối.`}
      </p>
    </form>
  )
}
