import { complaintDue, dayOf, formatShortDay } from "@/features/home"
import type { Complaint, Step } from "@/features/home"

const shortDayOf = (at?: string | null) =>
  at ? formatShortDay(dayOf(at)) : undefined

function dueNote(day: string, isOverdue: boolean) {
  const date = formatShortDay(day)
  return isOverdue ? `Đã quá hạn ${date}` : `Chậm nhất ${date}`
}

export function stepsOf(complaint: Complaint): Array<Step> {
  const { status, details, is_overdue: isOverdue } = complaint
  const isAcknowledged = status !== "received"
  const isAnswered = status === "answered"

  const sent: Step = {
    label: "Đã gửi",
    state: "done",
    note: formatShortDay(complaint.received_on),
  }
  const acknowledged: Step = isAcknowledged
    ? {
        label: "Phòng khám đã nhận",
        state: "done",
        note: shortDayOf(details?.acknowledged_at),
      }
    : {
        label: "Chờ phòng khám xác nhận",
        state: "current",
        note: dueNote(complaint.ack_due_on, isOverdue),
      }
  const handling: Step = {
    label: "Xử lý",
    state: "upcoming",
  }
  if (status === "acknowledged") {
    handling.label = "Đang xử lý"
    handling.state = "current"
    handling.note = dueNote(complaintDue(complaint)!, isOverdue)
  }
  if (isAnswered) {
    handling.label = "Đã xử lý"
    handling.state = "done"
  }
  const answered: Step = {
    label: isAnswered ? "Đã trả lời" : "Trả lời",
    state: isAnswered ? "done" : "upcoming",
    note: shortDayOf(details?.answered_at),
  }
  return [sent, acknowledged, handling, answered]
}
