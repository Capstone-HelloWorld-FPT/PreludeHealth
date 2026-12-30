import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  Loaded,
  formatMoment,
  skillLabels,
  useChange,
} from "@/features/home"
import { patientQueries } from "@/features/patients"
import type { EpisodeOrder } from "@/features/patients"

import { FormDialog } from "./forms"
import { AssessButton, ScoreButton } from "./order-buttons"
import { OrderDetails } from "./order-details"
import {
  isOpenAssessment,
  orderName,
  orderStatus,
  therapistOf,
} from "./order-words"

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
  const [openedId, setOpenedId] = useState<string | null>(null)
  const opened = orders.data?.find((order) => order.id === openedId)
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
                  className="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 px-3 py-1.5 text-sm"
                >
                  <span className="font-medium">{orderName(order)}</span>
                  <span className="text-muted-foreground">
                    {[therapistOf(order), orderStatus[order.status]]
                      .filter(Boolean)
                      .join(" · ")}
                  </span>
                  <span className="ml-auto flex gap-1">
                    {mayScore && isOpenAssessment(order) && (
                      <ScoreButton orderId={order.id} />
                    )}
                    <Button
                      variant="outline"
                      size="sm"
                      aria-label={`Xem chi tiết chỉ định ${skillLabels[order.skill]} lúc ${formatMoment(order.created_at)}`}
                      onClick={() => setOpenedId(order.id)}
                    >
                      Xem chi tiết
                    </Button>
                  </span>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
      {opened && (
        <OrderDetails
          order={opened}
          episodeId={episodeId}
          mayScore={mayScore}
          onCancel={
            onAssess &&
            (() => {
              setOpenedId(null)
              setCancelling(opened)
            })
          }
          onClose={() => setOpenedId(null)}
        />
      )}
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
