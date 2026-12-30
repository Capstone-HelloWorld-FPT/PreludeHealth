import { cn } from "@/lib/utils"
import type { Complaint } from "@/features/home"

import { stepsOf } from "./complaint-steps"
import type { Step } from "./complaint-steps"

const stateLabels: Record<Step["state"], string> = {
  done: "Đã xong",
  current: "Đang ở bước này",
  upcoming: "Chưa tới",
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
