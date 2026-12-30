import { skillLabels, titled } from "@/features/home"
import type { EpisodeOrder } from "@/features/patients"

export const orderStatus: Record<EpisodeOrder["status"], string> = {
  waiting: "Chờ kỹ thuật viên",
  assigned: "Đã phân công",
  completed: "Hoàn thành",
  cancelled: "Đã hủy",
}

export const orderKinds: Record<string, string> = {
  therapy: "Tập trị liệu",
  assessment: "Lượng giá",
}

export const orderName = ({ kind, skill }: EpisodeOrder) =>
  `${skillLabels[skill]}${kind === "assessment" ? " (lượng giá)" : ""}`

export const isOpenOrder = ({ status }: EpisodeOrder) =>
  status === "waiting" || status === "assigned"

export const isOpenAssessment = (order: EpisodeOrder) =>
  order.kind === "assessment" && isOpenOrder(order)

export const therapistOf = ({ therapist }: EpisodeOrder) =>
  therapist && titled(therapist.full_name, "therapist")

export function whoWillScore(order: EpisodeOrder) {
  const therapist = therapistOf(order)
  return therapist
    ? `${therapist} sẽ chấm điểm.`
    : "Đã chỉ định lượng giá, đang chờ phân công kỹ thuật viên."
}

export function whatIsNext(order: EpisodeOrder) {
  const therapist = therapistOf(order)
  if (order.kind === "assessment") {
    return therapist
      ? `${therapist} sẽ chấm điểm, chỉ định hoàn thành khi điểm được lưu.`
      : "Đang chờ phân công kỹ thuật viên chấm điểm."
  }
  return therapist
    ? `${therapist} sẽ cho tập theo các buổi đã đặt, cho đến khi đóng đợt điều trị.`
    : "Đang chờ phân công kỹ thuật viên, sau đó đặt buổi tập."
}
