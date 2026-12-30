import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  Loaded,
  dayOf,
  formatBirthDate,
  formatMoment,
  skillLabels,
  useChange,
  titled,
} from "@/features/home"
import { patientQueries } from "@/features/patients"
import type { EpisodeOrder } from "@/features/patients"

import { trainingQueries } from "../api/training"
import { FormDialog } from "./forms"

const orderStatus: Record<EpisodeOrder["status"], string> = {
  waiting: "Chờ kỹ thuật viên",
  assigned: "",
  completed: "Hoàn thành",
  cancelled: "Đã hủy",
}

const timesOf = ({ status, created_at, assigned_at, ended_at }: EpisodeOrder) =>
  [
    `Chỉ định lúc ${formatMoment(created_at)}`,
    assigned_at && `Giao kỹ thuật viên lúc ${formatMoment(assigned_at)}`,
    ended_at &&
      `${status === "cancelled" ? "Hủy" : "Hoàn thành"} lúc ${formatMoment(ended_at)}`,
  ]
    .filter(Boolean)
    .join(" · ")

const isOpenAssessment = ({ kind, status }: EpisodeOrder) =>
  kind === "assessment" && (status === "waiting" || status === "assigned")

/** What the main doctor ordered. The buttons are only there for who may order. */
export function Orders({
  episodeId,
  mayScore,
  onAssess,
  onTrain,
}: {
  episodeId: string
  mayScore: boolean
  onAssess?: () => void
  onTrain?: () => void
}) {
  const orders = useQuery(patientQueries.orders(episodeId))
  const [cancelling, setCancelling] = useState<EpisodeOrder | null>(null)
  // Whoever only looks may not list orders.
  if (orders.isError && !onAssess) return null

  return (
    <Group
      title="Chỉ định tập và lượng giá"
      count={orders.data?.length}
      actions={
        onAssess && (
          <>
            <AssessButton onClick={onAssess} />
            {onTrain && (
              <Button variant="outline" size="sm" onClick={onTrain}>
                Chỉ định tập
              </Button>
            )}
          </>
        )
      }
    >
      <Loaded query={orders}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState
              title="Chưa có chỉ định nào"
              description={
                onAssess && !onTrain
                  ? "Chưa có lộ trình được duyệt nên chỉ chỉ định lượng giá được."
                  : undefined
              }
            />
          ) : (
            <ul>
              {list.map((order) => (
                <li
                  key={order.id}
                  className="flex min-h-11 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="font-medium">
                    {skillLabels[order.skill]}
                    {order.kind === "assessment" && " (lượng giá)"}
                  </span>
                  <span className="text-muted-foreground">
                    {[
                      order.therapist &&
                        titled(order.therapist.full_name, "therapist"),
                      order.session_count && `${order.session_count} buổi tập`,
                      orderStatus[order.status],
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                  {isOpenAssessment(order) && (
                    <span className="ml-auto flex gap-1">
                      {onAssess && (
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => setCancelling(order)}
                        >
                          Hủy chỉ định
                        </Button>
                      )}
                      {mayScore && (
                        <Button
                          variant="outline"
                          size="sm"
                          nativeButton={false}
                          render={
                            <Link
                              to="/assessments/$orderId"
                              params={{ orderId: order.id }}
                            />
                          }
                        >
                          Tự chấm
                        </Button>
                      )}
                    </span>
                  )}
                  <span className="basis-full text-xs text-muted-foreground">
                    {timesOf(order)}
                  </span>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
      {cancelling && (
        <CancelDialog order={cancelling} onClose={() => setCancelling(null)} />
      )}
    </Group>
  )
}

function CancelDialog({
  order,
  onClose,
}: {
  order: EpisodeOrder
  onClose: () => void
}) {
  const cancel = useChange({ success: "Đã hủy chỉ định.", onDone: onClose })
  return (
    <FormDialog
      title="Hủy chỉ định lượng giá?"
      description="Kỹ thuật viên sẽ không còn xem được người bệnh này để chấm điểm, và các buổi đã đặt sẽ bị hủy."
      submit="Hủy chỉ định"
      error={cancel.error}
      isDisabled={cancel.isPending}
      onSubmit={() =>
        cancel.mutate({
          method: "DELETE",
          path: `/api/therapy-orders/${order.id}`,
        })
      }
      onClose={onClose}
    />
  )
}

function AssessButton({ onClick }: { onClick: () => void }) {
  return (
    <Button variant="outline" size="sm" onClick={onClick}>
      Chỉ định lượng giá
    </Button>
  )
}

function whoWillScore(order: EpisodeOrder) {
  return order.therapist
    ? `${titled(order.therapist.full_name, "therapist")} sẽ chấm điểm.`
    : "Đã chỉ định lượng giá, đang chờ phân công kỹ thuật viên."
}

/** Every Barthel and FIM, whoever measured it. */
export function Scores({
  episodeId,
  isTherapist,
  onAssess,
}: {
  episodeId: string
  isTherapist: boolean
  onAssess?: () => void
}) {
  const scores = useQuery(trainingQueries.scores(episodeId))
  const orders = useQuery(patientQueries.orders(episodeId))
  const open = orders.data?.find(isOpenAssessment)
  const isUnordered = orders.data && !open
  // A therapist may measure only once the doctor ordered it.
  const waits =
    isTherapist && isUnordered ? "Chờ bác sĩ chẩn đoán và chỉ định." : undefined

  return (
    <Group title="Điểm lượng giá" count={scores.data?.length}>
      <Loaded query={scores}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState
              title="Chưa có điểm lượng giá"
              description={open ? whoWillScore(open) : waits}
              action={
                onAssess && isUnordered && <AssessButton onClick={onAssess} />
              }
            />
          ) : (
            <ul>
              {list.map((score) => (
                <li
                  key={score.id}
                  className="flex min-h-9 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="w-20 text-muted-foreground tabular-nums">
                    {formatBirthDate(dayOf(score.recorded_at))}
                  </span>
                  <span className="font-medium">
                    Barthel {score.barthel}
                    {score.fim !== null && ` · FIM ${score.fim}`}
                  </span>
                  <span className="ml-auto text-muted-foreground">
                    Người thực hiện:{" "}
                    {titled(
                      score.recorded_by.full_name,
                      score.recorded_by_title
                    )}
                  </span>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
    </Group>
  )
}
