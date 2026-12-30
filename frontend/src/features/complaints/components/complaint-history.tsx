import {
  Timeline,
  afterEverything,
  formatShortDay,
  formatMoment,
  sendingEntry,
  timelineEntry,
  titled,
  toldWays,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { channelWays, movedTo } from "./complaint-words"

type Details = NonNullable<Complaint["details"]>

const reasonLine = (reason: string | null | false) =>
  reason && `Lý do: ${reason}`

function answer(details: Details, isForStaff: boolean) {
  const way = details.answered_via && toldWays[details.answered_via]
  const name =
    details.answered_by &&
    titled(details.answered_by, details.answered_by_title)
  const isByLetter = !details.answer
  const writer = (!isByLetter && name) || "Phòng khám"

  const { other_via_reason: whyAnotherWay } = details

  return timelineEntry(`${writer} đã trả lời`, details.answered_at, [
    way,
    whyAnotherWay && `Lý do đổi cách trả lời: ${whyAnotherWay}`,
    isForStaff && isByLetter && name && `${name} ghi lại việc gửi thư`,
  ])
}

function historyOf(
  complaint: Complaint,
  showsReasons: boolean,
  isForStaff: boolean
) {
  const { details } = complaint
  if (!details) return []
  const isAtTheClinic = complaint.channel !== "app"
  const sender = details.handling?.is_patient_sender
    ? `${details.sender_name} (người bệnh)`
    : details.sender_name

  const entries = [
    sendingEntry(
      `Khiếu nại ${channelWays[complaint.channel].toLowerCase()}`,
      {
        isAtTheClinic,
        receivedOn: complaint.received_on,
        typedAt: details.sent_at,
      },
      [
        isForStaff && sender,
        isForStaff &&
          isAtTheClinic &&
          `Ghi vào hệ thống lúc ${formatMoment(details.sent_at)}`,
      ]
    ),
  ]
  if (details.acknowledged_at) {
    entries.push(
      timelineEntry("Phòng khám đã nhận", details.acknowledged_at, [
        details.acknowledged_by &&
          titled(details.acknowledged_by, details.acknowledged_by_title),
      ])
    )
  }
  if (details.rerouted_at) {
    const mover =
      details.rerouted_by &&
      titled(details.rerouted_by, details.rerouted_by_title)
    entries.push(
      timelineEntry(movedTo[details.answering_role], details.rerouted_at, [
        mover && `${mover} chuyển`,
        reasonLine(showsReasons && details.reroute_reason),
      ])
    )
  }
  if (complaint.extended_due_on) {
    entries.push(
      timelineEntry(
        `Phòng khám dời hạn trả lời tới ngày ${formatShortDay(complaint.extended_due_on)}`,
        details.extended_at,
        [reasonLine(showsReasons && details.extension_reason)],
        details.extended_at ?? details.answered_at ?? afterEverything
      )
    )
  }
  if (details.answered_at) entries.push(answer(details, isForStaff))

  return entries
}

export function ComplaintHistory({
  complaint,
  showsReasons = true,
  label = "Các bước đã qua",
  isForStaff = false,
}: {
  complaint: Complaint
  showsReasons?: boolean
  label?: string
  isForStaff?: boolean
}) {
  return (
    <Timeline
      label={label}
      entries={historyOf(complaint, showsReasons, isForStaff)}
    />
  )
}
