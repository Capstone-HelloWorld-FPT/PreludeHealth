import type { DocumentStatus, PageRange, PdfDocument } from "../../types"

export const STATUS_LABELS: Record<DocumentStatus, string> = {
  uploaded: "Not processed",
  processing: "Processing",
  ready: "Ready to review",
  failed: "Failed",
}

export const statusText = ({ status, pages_done, page_count }: PdfDocument) =>
  status !== "uploaded" && pages_done < page_count
    ? `${STATUS_LABELS[status]} (${pages_done}/${page_count} pages read)`
    : STATUS_LABELS[status]

const megabytes = new Intl.NumberFormat("en", { maximumFractionDigits: 1 })

export const fileSize = (bytes: number) =>
  bytes < 1024 * 1024
    ? `${Math.ceil(bytes / 1024)} KB`
    : `${megabytes.format(bytes / 1024 / 1024)} MB`

export const rangeText = ({ from, to }: PageRange) =>
  from === to ? String(from) : `${from}–${to}`

/** The pages between those that were read. */
export function unreadPages({ pages_read, page_count }: PdfDocument) {
  const unread: Array<PageRange> = []
  let next = 1
  for (const { from, to } of pages_read) {
    if (from > next) unread.push({ from: next, to: from - 1 })
    next = to + 1
  }
  if (next <= page_count) unread.push({ from: next, to: page_count })
  return unread
}
