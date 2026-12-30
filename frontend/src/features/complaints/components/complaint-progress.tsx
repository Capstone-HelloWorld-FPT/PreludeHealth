import { StepBar } from "@/features/home"
import type { Complaint } from "@/features/home"

import { stepsOf } from "./complaint-steps"

export function ComplaintProgress({ complaint }: { complaint: Complaint }) {
  return (
    <StepBar
      label="Tiến trình khiếu nại"
      steps={stepsOf(complaint)}
      isOverdue={complaint.is_overdue}
    />
  )
}
