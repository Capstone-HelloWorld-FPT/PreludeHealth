import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Group, Loaded, dayOf, formatBirthDate, titled } from "@/features/home"
import { patientQueries } from "@/features/patients"

import { trainingQueries } from "../api/training"
import { AssessButton } from "./order-buttons"
import { isOpenAssessment, whoWillScore } from "./order-words"
import { ScoreDetails } from "./score-details"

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
  const [openedId, setOpenedId] = useState<string | null>(null)
  const open = orders.data?.find(isOpenAssessment)
  const isUnordered = orders.data && !open
  // A therapist may measure only once the doctor ordered it.
  const waits =
    isTherapist && isUnordered ? "Chờ bác sĩ chẩn đoán và chỉ định." : undefined
  const at = scores.data?.findIndex((score) => score.id === openedId) ?? -1
  const opened = scores.data?.[at]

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
                  className="flex min-h-11 flex-wrap items-center gap-x-3 gap-y-1 px-3 py-1.5 text-sm"
                >
                  <span className="w-20 text-muted-foreground tabular-nums">
                    {formatBirthDate(dayOf(score.recorded_at))}
                  </span>
                  <span className="font-medium">
                    Barthel {score.barthel}
                    {score.fim !== null && ` · FIM ${score.fim}`}
                  </span>
                  <span className="text-muted-foreground">
                    Người thực hiện:{" "}
                    {titled(
                      score.recorded_by.full_name,
                      score.recorded_by_title
                    )}
                  </span>
                  <Button
                    variant="outline"
                    size="sm"
                    className="ml-auto"
                    aria-label={`Xem chi tiết điểm ngày ${formatBirthDate(dayOf(score.recorded_at))}, Barthel ${score.barthel}`}
                    onClick={() => setOpenedId(score.id)}
                  >
                    Xem chi tiết
                  </Button>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
      {opened && (
        <ScoreDetails
          score={opened}
          previous={scores.data?.[at + 1]}
          order={orders.data?.find((order) => order.id === opened.order_id)}
          onClose={() => setOpenedId(null)}
        />
      )}
    </Group>
  )
}
