import { formatMoment, formatShortDay } from "@/features/home"
import type { Complaint } from "@/features/home"

import { answererNames, channelNames, toldHow } from "./complaint-words"

type Entry = {
  title: string
  at: string | null
  sortsAt: string
  lines: Array<string | null | false | undefined>
}

type Details = NonNullable<Complaint["details"]>

const afterEverything = "9999-12-31T00:00:00Z"

function entry(
  title: string,
  at: string | null,
  lines: Entry["lines"],
  sortsAt = at ?? afterEverything
): Entry {
  return { title, at, sortsAt, lines }
}

function acknowledgement(details: Details) {
  const via = details.acknowledged_via
  const told = via && `Báo ${toldHow[via]}`
  const byWhom =
    details.acknowledged_by ?? (via === "app" && "Ứng dụng tự xác nhận khi gửi")
  return entry("Phòng khám đã nhận", details.acknowledged_at, [byWhom, told])
}

function answer(details: Details) {
  const via = details.answered_via
  const told = via && `Trả lời ${toldHow[via]}`
  return entry("Đã trả lời", details.answered_at, [details.answered_by, told])
}

function historyOf(complaint: Complaint, showsReasons: boolean) {
  const { details } = complaint
  if (!details) return []

  const entries = [entry(channelNames[complaint.channel], details.sent_at, [])]
  if (details.acknowledged_at) entries.push(acknowledgement(details))
  if (details.rerouted_at) {
    const reason = showsReasons && details.reroute_reason
    entries.push(
      entry("Chuyển khiếu nại", details.rerouted_at, [
        details.rerouted_by,
        `Người trả lời: ${answererNames[details.answering_role]}`,
        reason && `Lý do: ${reason}`,
      ])
    )
  }
  if (complaint.extended_due_on) {
    const reason = showsReasons && details.extension_reason
    const via = details.extension_told_via
    entries.push(
      entry(
        `Hẹn trả lời ngày ${formatShortDay(complaint.extended_due_on)}`,
        details.extended_at,
        [reason && `Lý do: ${reason}`, via && `Báo ${toldHow[via]}`],
        details.extended_at ?? details.answered_at ?? afterEverything
      )
    )
  }
  if (details.answered_at) entries.push(answer(details))

  return entries.sort(
    (first, second) => Date.parse(first.sortsAt) - Date.parse(second.sortsAt)
  )
}

export function ComplaintHistory({
  complaint,
  showsReasons = true,
}: {
  complaint: Complaint
  showsReasons?: boolean
}) {
  return (
    <ol aria-label="Các bước đã qua" className="space-y-3 border-l pl-4">
      {historyOf(complaint, showsReasons).map(({ title, at, lines }) => (
        <li key={title}>
          <p className="font-medium">{title}</p>
          {at && (
            <p className="text-xs text-muted-foreground">{formatMoment(at)}</p>
          )}
          {lines.filter(Boolean).map((line) => (
            <p key={String(line)} className="whitespace-pre-wrap">
              {line}
            </p>
          ))}
        </li>
      ))}
    </ol>
  )
}
