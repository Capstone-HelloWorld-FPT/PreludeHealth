import type { Examination } from "../api/examinations"

export function emergencyReason(examination: Examination) {
  if (examination.is_new_stroke_suspected) return "Nghi đột quỵ mới"
  if (examination.is_time_stage_uncertain) return "Đột quỵ có thể dưới 24 giờ"
  return "Đột quỵ dưới 24 giờ"
}
