import { cn } from "@/lib/utils"
import { dayOf, formatShortDay } from "@/features/home"
import type { Complaint } from "@/features/home"

type Step = {
  label: string
  state: "done" | "current" | "upcoming"
  note?: string
}

const stateLabels: Record<Step["state"], string> = {
  done: "Đã xong",
  current: "Đang ở bước này",
  upcoming: "Chưa tới",
}

const shortDayOf = (at?: string | null) =>
  at ? formatShortDay(dayOf(at)) : undefined

function dueNote(day: string, isOverdue: boolean) {
  const date = formatShortDay(day)
  return isOverdue ? `Đã quá hạn ${date}` : `Chậm nhất ${date}`
}

function stepsOf(complaint: Complaint): Array<Step> {
  const { status, details, is_overdue: isOverdue } = complaint
  const isAcknowledged = status !== "received"
  const isAnswered = status === "answered"
  const answerDue = complaint.extended_due_on ?? complaint.answer_due_on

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
    handling.note = dueNote(answerDue, isOverdue)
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

export function ComplaintProgress({ complaint }: { complaint: Complaint }) {
  return (
    <ol aria-label="Tiến trình khiếu nại" className="grid grid-cols-4 gap-1.5">
      {stepsOf(complaint).map(({ label, state, note }) => (
        <li
          key={label}
          aria-current={state === "current" ? "step" : undefined}
          className="text-xs"
        >
          <span
            aria-hidden
            className={cn(
              "mb-2 block h-1.5 rounded-full",
              state === "done" && "bg-lagoon",
              state === "current" && "bg-lagoon/50",
              state === "upcoming" && "bg-muted"
            )}
          />
          <span
            className={cn(
              "block",
              state === "current" && "font-semibold",
              state === "upcoming" && "text-muted-foreground"
            )}
          >
            {label}
          </span>
          <span className="sr-only">{stateLabels[state]}</span>
          {note && (
            <span
              className={cn(
                "block",
                state === "current" && complaint.is_overdue
                  ? "text-destructive"
                  : "text-muted-foreground"
              )}
            >
              {note}
            </span>
          )}
        </li>
      ))}
    </ol>
  )
}
