import { dataRequestDue, dayOf, formatShortDay } from "@/features/home"
import type { DataRequest, Step } from "@/features/home"

const shortDayOf = (at?: string | null) =>
  at ? formatShortDay(dayOf(at)) : undefined

function dueNote(day: string, isOverdue: boolean) {
  const date = formatShortDay(day)
  return isOverdue ? `Đã quá hạn ${date}` : `Chậm nhất ${date}`
}

export function stepsOf(request: DataRequest): Array<Step> {
  const { status, details, is_overdue: isOverdue } = request
  const isTold = status !== "received"
  const isAnswered = status === "answered"

  const sent: Step = {
    label: "Đã gửi",
    state: "done",
    note: formatShortDay(request.received_on),
  }
  const told: Step = isTold
    ? {
        label: "Đã báo cách xử lý",
        state: "done",
        note: shortDayOf(details?.acknowledged_at),
      }
    : {
        label: "Chờ báo cách xử lý",
        state: "current",
        note: dueNote(request.ack_due_on, isOverdue),
      }
  const doing: Step = { label: "Thực hiện", state: "upcoming" }
  if (status === "in_progress") {
    doing.label = "Đang thực hiện"
    doing.state = "current"
    doing.note = dueNote(dataRequestDue(request)!, isOverdue)
  }
  if (isAnswered) {
    doing.label = "Đã xử lý"
    doing.state = "done"
  }
  const answered: Step = {
    label: isAnswered ? "Đã trả lời" : "Trả lời",
    state: isAnswered ? "done" : "upcoming",
    note: shortDayOf(details?.answered_at),
  }
  return [sent, told, doing, answered]
}
