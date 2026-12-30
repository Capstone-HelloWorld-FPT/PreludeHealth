import {
  Timeline,
  afterEverything,
  formatShortDay,
  timelineEntry,
  titled,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { channelNames, handlerRoleNames, toldHow } from "./data-request-words"

type Details = NonNullable<DataRequest["details"]>

function acknowledgement(details: Details) {
  const via = details.acknowledged_via
  return timelineEntry("Đã báo cách xử lý", details.acknowledged_at, [
    details.acknowledged_by &&
      titled(details.acknowledged_by, details.acknowledged_by_title),
    via && `Báo ${toldHow[via]}`,
  ])
}

function extension(details: Details, newDue: string) {
  const via = details.extension_told_via
  return timelineEntry(
    `Hẹn làm xong ngày ${formatShortDay(newDue)}`,
    details.extended_at,
    [
      details.extension_reason && `Lý do: ${details.extension_reason}`,
      via && `Báo ${toldHow[via]}`,
    ],
    details.extended_at ?? details.answered_at ?? afterEverything
  )
}

function historyOf(request: DataRequest) {
  const { details } = request
  if (!details) return []

  const entries = [
    timelineEntry(channelNames[request.channel], details.sent_at, []),
  ]
  if (details.acknowledged_at) entries.push(acknowledgement(details))
  if (details.handler_changed_at) {
    const reason = details.handler_reason
    entries.push(
      timelineEntry("Chuyển người xử lý", details.handler_changed_at, [
        details.handler_changed_by &&
          titled(details.handler_changed_by, details.handler_changed_by_title),
        `Người xử lý: ${handlerRoleNames[details.handler_role]}`,
        reason && `Lý do: ${reason}`,
      ])
    )
  }
  if (request.extended_due_on) {
    entries.push(extension(details, request.extended_due_on))
  }
  if (details.answered_at) {
    const via = details.answered_via
    entries.push(
      timelineEntry("Đã trả lời", details.answered_at, [
        details.answered_by &&
          titled(details.answered_by, details.answered_by_title),
        via && `Trả lời ${toldHow[via]}`,
      ])
    )
  }
  return entries
}

export function DataRequestHistory({ request }: { request: DataRequest }) {
  return <Timeline label="Các bước đã qua" entries={historyOf(request)} />
}
