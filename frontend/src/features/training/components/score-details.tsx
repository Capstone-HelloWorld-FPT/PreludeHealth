import {
  Fact,
  ScrollingDialog,
  formatMoment,
  skillLabels,
  titled,
} from "@/features/home"
import type { EpisodeOrder } from "@/features/patients"

import type { Score } from "../api/training"

function changeOf(name: string, now: number, before: number) {
  if (now === before) return `${name} không đổi`
  return `${name} ${now > before ? "tăng" : "giảm"} ${Math.abs(now - before)} điểm`
}

function orderedBy(order: EpisodeOrder | undefined) {
  if (!order) return "Chỉ định lượng giá"
  return `Chỉ định lượng giá ${skillLabels[order.skill]} của ${titled(order.doctor.full_name, "doctor")} lúc ${formatMoment(order.created_at)}`
}

export function ScoreDetails({
  score,
  previous,
  order,
  onClose,
}: {
  score: Score
  previous?: Score
  order?: EpisodeOrder
  onClose: () => void
}) {
  return (
    <ScrollingDialog title="Chi tiết điểm lượng giá" onClose={onClose}>
      <dl className="grid gap-x-6 gap-y-3 text-sm sm:grid-cols-2">
        <Fact label="Barthel">{score.barthel} trên 100</Fact>
        <Fact label="FIM">
          {score.fim === null ? "Không chấm" : `${score.fim} trên 126`}
        </Fact>
        <Fact label="Người thực hiện">
          {titled(score.recorded_by.full_name, score.recorded_by_title)}
        </Fact>
        <Fact label="Thời gian chấm">{formatMoment(score.recorded_at)}</Fact>
        <Fact label="Chấm theo">
          {score.order_id ? orderedBy(order) : "Lần khám của bác sĩ"}
        </Fact>
        {previous && (
          <Fact label="So với lần chấm trước">
            <span className="block">
              {changeOf("Barthel", score.barthel, previous.barthel)}
            </span>
            {score.fim !== null && previous.fim !== null && (
              <span className="block">
                {changeOf("FIM", score.fim, previous.fim)}
              </span>
            )}
          </Fact>
        )}
      </dl>
    </ScrollingDialog>
  )
}
