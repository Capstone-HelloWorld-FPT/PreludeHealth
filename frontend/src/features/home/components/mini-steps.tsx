import { cn } from "@/lib/utils"

import { formatShortDay, timeLeft } from "../clinic-time"
import { currentIndexOf } from "../steps"
import type { Step } from "../steps"
import { segmentColors } from "./step-colors"

export function MiniSteps({
  steps,
  due,
  isOverdue,
}: {
  steps: Array<Step>
  due: string | null
  isOverdue: boolean
}) {
  const index = currentIndexOf(steps)
  const { label, note } = steps[index]
  const position = `Bước ${index + 1} trên ${steps.length}: ${label}`
  const dueLine = due && `Chậm nhất ${formatShortDay(due)}, ${timeLeft(due)}`
  const spokenDue =
    due && `, chậm nhất ngày ${formatShortDay(due)}, ${timeLeft(due)}`
  const answeredOn = note ? ` ${note}` : ""
  const spoken = due ? spokenDue : note && ` ngày ${note}`

  return (
    <div className="w-full space-y-1 text-xs">
      <div aria-hidden className="grid grid-cols-4 gap-1">
        {steps.map((step) => (
          <span
            key={step.label}
            className={cn("h-1.5 rounded-full", segmentColors[step.state])}
          />
        ))}
      </div>
      <p aria-hidden className="font-semibold">
        {due ? label : `${label}${answeredOn}`}
      </p>
      {dueLine && (
        <p
          aria-hidden
          className={cn(
            isOverdue ? "font-medium text-destructive" : "text-muted-foreground"
          )}
        >
          {dueLine}
        </p>
      )}
      <p className="sr-only">
        {position}
        {spoken}
      </p>
    </div>
  )
}
