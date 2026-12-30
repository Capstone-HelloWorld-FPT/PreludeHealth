import {
  Timeline,
  afterEverything,
  formatShortDay,
  timelineEntry,
  titled,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { answererNames, channelNames, toldHow } from "./complaint-words"

type Details = NonNullable<Complaint["details"]>

function acknowledgement(details: Details) {
  const via = details.acknowledged_via
  const told = via && `Báo ${toldHow[via]}`
  const byWhom = details.acknowledged_by
    ? titled(details.acknowledged_by, details.acknowledged_by_title)
    : via === "app" && "Ứng dụng tự xác nhận khi gửi"
  return timelineEntry("Phòng khám đã nhận", details.acknowledged_at, [
    byWhom,
    told,
  ])
}

function answer(details: Details) {
  const via = details.answered_via
  const told = via && `Trả lời ${toldHow[via]}`
  return timelineEntry("Đã trả lời", details.answered_at, [
    details.answered_by &&
      titled(details.answered_by, details.answered_by_title),
    told,
  ])
}

function historyOf(
  complaint: Complaint,
  showsReasons: boolean,
  names: typeof answererNames
) {
  const { details } = complaint
  if (!details) return []
  const recorder = details.handling?.recorded_by
  const recorderTitle = details.handling?.recorded_by_title

  const entries = [
    timelineEntry(channelNames[complaint.channel], details.sent_at, [
      recorder && `Người ghi: ${titled(recorder, recorderTitle)}`,
    ]),
  ]
  if (details.acknowledged_at) entries.push(acknowledgement(details))
  if (details.rerouted_at) {
    const reason = showsReasons && details.reroute_reason
    entries.push(
      timelineEntry("Chuyển khiếu nại", details.rerouted_at, [
        details.rerouted_by &&
          titled(details.rerouted_by, details.rerouted_by_title),
        `Người trả lời: ${names[details.answering_role]}`,
        reason && `Lý do: ${reason}`,
      ])
    )
  }
  if (complaint.extended_due_on) {
    const reason = showsReasons && details.extension_reason
    const via = details.extension_told_via
    entries.push(
      timelineEntry(
        `Hẹn trả lời ngày ${formatShortDay(complaint.extended_due_on)}`,
        details.extended_at,
        [reason && `Lý do: ${reason}`, via && `Báo ${toldHow[via]}`],
        details.extended_at ?? details.answered_at ?? afterEverything
      )
    )
  }
  if (details.answered_at) entries.push(answer(details))

  return entries
}

export function ComplaintHistory({
  complaint,
  showsReasons = true,
  label = "Các bước đã qua",
  names = answererNames,
}: {
  complaint: Complaint
  showsReasons?: boolean
  label?: string
  names?: typeof answererNames
}) {
  return (
    <Timeline
      label={label}
      entries={historyOf(complaint, showsReasons, names)}
    />
  )
}
