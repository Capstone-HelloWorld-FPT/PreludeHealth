import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import {
  Fact,
  ScrollingDialog,
  StepBar,
  formatMoment,
  skillLabels,
  titled,
} from "@/features/home"
import type { Step } from "@/features/home"
import type { EpisodeOrder } from "@/features/patients"

import { trainingQueries } from "../api/training"
import { ScoreButton } from "./order-buttons"
import {
  isOpenAssessment,
  isOpenOrder,
  orderKinds,
  therapistOf,
  whatIsNext,
} from "./order-words"

function stepsOf({
  status,
  created_at,
  assigned_at,
  ended_at,
}: EpisodeOrder): Array<Step> {
  const at = (moment?: string | null) =>
    moment ? formatMoment(moment) : undefined
  const made: Step = {
    label: "Đã chỉ định",
    state: "done",
    note: at(created_at),
  }
  const given: Array<Step> = assigned_at
    ? [{ label: "Đã giao kỹ thuật viên", state: "done", note: at(assigned_at) }]
    : status === "waiting"
      ? [{ label: "Chờ giao kỹ thuật viên", state: "current" }]
      : []
  if (status === "cancelled") {
    return [
      made,
      ...given,
      { label: "Đã hủy", state: "done", note: at(ended_at) },
    ]
  }
  const end: Step = {
    label: "Hoàn thành",
    state:
      status === "completed"
        ? "done"
        : status === "assigned"
          ? "current"
          : "upcoming",
    note: status === "completed" ? at(ended_at) : undefined,
  }
  return [made, ...given, end]
}

export function OrderDetails({
  order,
  episodeId,
  mayScore,
  onCancel,
  onClose,
}: {
  order: EpisodeOrder
  episodeId: string
  mayScore: boolean
  onCancel?: () => void
  onClose: () => void
}) {
  const scores = useQuery(trainingQueries.scores(episodeId))
  const score = scores.data?.find((it) => it.order_id === order.id)
  const mayCancel = isOpenAssessment(order) && onCancel
  const mayScoreThis = isOpenAssessment(order) && mayScore

  return (
    <ScrollingDialog
      title="Chi tiết chỉ định"
      onClose={onClose}
      footer={
        (mayCancel || mayScoreThis) && (
          <DialogFooter>
            {mayCancel && (
              <Button variant="ghost" size="sm" onClick={onCancel}>
                Hủy chỉ định
              </Button>
            )}
            {mayScoreThis && <ScoreButton orderId={order.id} />}
          </DialogFooter>
        )
      }
    >
      <StepBar
        label="Các bước của chỉ định"
        steps={stepsOf(order)}
        isOverdue={false}
      />
      <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
        <Fact label="Loại chỉ định">{orderKinds[order.kind]}</Fact>
        <Fact label="Chuyên môn">{skillLabels[order.skill]}</Fact>
        <Fact label="Bác sĩ chỉ định">
          {titled(order.doctor.full_name, "doctor")}
        </Fact>
        <Fact label="Kỹ thuật viên">
          {therapistOf(order) ?? "Chưa phân công"}
        </Fact>
        {order.kind === "therapy" && order.session_count && (
          <Fact label="Số buổi tập">{order.session_count}</Fact>
        )}
        {score && (
          <Fact label="Kết quả">
            <span className="block">Barthel {score.barthel} trên 100</span>
            {score.fim !== null && (
              <span className="block">FIM {score.fim} trên 126</span>
            )}
          </Fact>
        )}
      </dl>
      {isOpenOrder(order) && <p className="text-sm">{whatIsNext(order)}</p>}
    </ScrollingDialog>
  )
}
