import { cn } from "@/lib/utils"

import type { Step } from "../steps"
import { segmentColors } from "./step-colors"

const stateLabels: Record<Step["state"], string> = {
  done: "Đã xong",
  current: "Đang ở bước này",
  upcoming: "Chưa tới",
}

export function StepBar({
  label,
  steps,
  isOverdue,
}: {
  label: string
  steps: Array<Step>
  isOverdue: boolean
}) {
  return (
    <ol aria-label={label} className="grid auto-cols-fr grid-flow-col gap-1.5">
      {steps.map(({ label: name, state, note }) => (
        <li
          key={name}
          aria-current={state === "current" ? "step" : undefined}
          className="text-xs"
        >
          <span
            aria-hidden
            className={cn(
              "mb-2 block h-1.5 rounded-full",
              segmentColors[state]
            )}
          />
          <span
            className={cn(
              "block",
              state === "current" && "font-semibold",
              state === "upcoming" && "text-muted-foreground"
            )}
          >
            {name}
          </span>
          <span className="sr-only">{stateLabels[state]}</span>
          {note && (
            <span
              className={cn(
                "block",
                state === "current" && isOverdue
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
