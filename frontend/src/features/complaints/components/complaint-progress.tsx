import { StepBar } from "@/features/home"
import type { Complaint } from "@/features/home"

import { stepsOf } from "./complaint-steps"

export function ComplaintProgress({
  complaint,
  withDates = true,
}: {
  complaint: Complaint
  withDates?: boolean
}) {
  const steps = stepsOf(complaint)

  return (
    <StepBar
      label="Tiến trình khiếu nại"
      steps={
        withDates ? steps : steps.map(({ label, state }) => ({ label, state }))
      }
      isOverdue={complaint.is_overdue}
    />
  )
}
