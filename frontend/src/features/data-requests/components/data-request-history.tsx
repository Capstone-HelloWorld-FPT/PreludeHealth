import {
  Timeline,
  afterEverything,
  formatShortDay,
  sendingEntry,
  timelineEntry,
  titled,
  toldWays,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { channelWays, handlerRoleNames } from "./data-request-words"

type Details = NonNullable<DataRequest["details"]>

const reasonLine = (reason: string | null | false) =>
  reason && `Lý do: ${reason}`

function acknowledgement(details: Details) {
  return timelineEntry(
    "Phòng khám đã báo cách xử lý",
    details.acknowledged_at,
    [
      details.acknowledged_by &&
        titled(details.acknowledged_by, details.acknowledged_by_title),
    ]
  )
}

function handlerChange(details: Details) {
  const mover =
    details.handler_changed_by &&
    titled(details.handler_changed_by, details.handler_changed_by_title)
  return timelineEntry(
    `Chuyển cho ${handlerRoleNames[details.handler_role]}`,
    details.handler_changed_at,
    [mover && `${mover} chuyển`, reasonLine(details.handler_reason)]
  )
}

function extension(details: Details, newDue: string) {
  return timelineEntry(
    `Phòng khám dời hạn làm xong tới ngày ${formatShortDay(newDue)}`,
    details.extended_at,
    [reasonLine(details.extension_reason)],
    details.extended_at ?? details.answered_at ?? afterEverything
  )
}

function answer(details: Details) {
  const name =
    details.answered_by &&
    titled(details.answered_by, details.answered_by_title)
  return timelineEntry(
    `${name || "Phòng khám"} đã trả lời`,
    details.answered_at,
    [details.answered_via && toldWays[details.answered_via]]
  )
}

function historyOf(request: DataRequest) {
  const { details } = request
  if (!details) return []

  const entries = [
    sendingEntry(
      `Yêu cầu ${channelWays[request.channel].toLowerCase()}`,
      {
        isAtTheClinic: request.channel !== "app",
        receivedOn: request.received_on,
        typedAt: details.sent_at,
      },
      []
    ),
  ]
  if (details.acknowledged_at) entries.push(acknowledgement(details))
  if (details.handler_changed_at) entries.push(handlerChange(details))
  if (request.extended_due_on) {
    entries.push(extension(details, request.extended_due_on))
  }
  if (details.answered_at) entries.push(answer(details))
  return entries
}

export function DataRequestHistory({ request }: { request: DataRequest }) {
  return <Timeline label="Các bước đã qua" entries={historyOf(request)} />
}
