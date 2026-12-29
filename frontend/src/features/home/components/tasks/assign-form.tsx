import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"

import { homeQueries, useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { skillLabels } from "../../labels"
import type { TherapyOrder } from "../../types"
import { FormError, Loaded } from "./parts"

export function AssignForm({
  order,
  onDone,
}: {
  order: TherapyOrder
  onDone: () => void
}) {
  const candidates = useQuery(homeQueries.candidates(order.id))
  const [therapistId, setTherapistId] = useState<number | null>(null)
  const assign = useChange({ success: "Đã phân công kỹ thuật viên.", onDone })
  const isAssessment = order.kind === "assessment"

  return (
    <>
      <p>
        {skillLabels[order.skill]}
        {isAssessment && ", chỉ lượng giá"}
        {order.session_count !== null && `, ${order.session_count} buổi tập`}
      </p>
      <Loaded query={candidates}>
        {(list) =>
          list.length === 0 ? (
            <p className="text-muted-foreground">
              {isAssessment
                ? "Không có kỹ thuật viên phù hợp đang trong ca hoặc còn khung giờ trống. Bác sĩ có thể tự chấm điểm."
                : "Không có kỹ thuật viên phù hợp còn khung giờ trống trong ca làm việc đã xác nhận."}
            </p>
          ) : (
            <fieldset>
              <legend className="text-xs text-muted-foreground">
                {isAssessment
                  ? "Kỹ thuật viên đang trong ca hoặc còn khung giờ trống"
                  : "Kỹ thuật viên còn khung giờ trống"}
              </legend>
              {list.map(({ therapist, is_working_now, next_slots }) => (
                <label
                  key={therapist.id}
                  className="flex cursor-pointer items-start gap-3 border-b py-3"
                >
                  <input
                    type="radio"
                    name="therapist"
                    className="mt-1 accent-cite"
                    checked={therapistId === therapist.id}
                    onChange={() => setTherapistId(therapist.id)}
                  />
                  <span>
                    <span className="block font-medium">
                      {therapist.full_name}
                      {therapist.id === order.preferred_therapist?.id &&
                        " (ưu tiên)"}
                    </span>
                    <span className="block text-xs text-muted-foreground">
                      {isAssessment && is_working_now && (
                        <span className="block">Đang trong ca</span>
                      )}
                      {next_slots.length > 0 &&
                        `Trống ${next_slots
                          .map((slot) => formatMoment(slot.starts_at))
                          .join(" · ")}`}
                    </span>
                  </span>
                </label>
              ))}
            </fieldset>
          )
        }
      </Loaded>
      <FormError error={assign.error} />
      <DialogFooter>
        <Button
          disabled={assign.isPending || therapistId === null}
          onClick={() =>
            assign.mutate({
              method: "PUT",
              path: `/api/therapy-orders/${order.id}/therapist`,
              body: { therapist_id: therapistId },
            })
          }
        >
          Phân công
        </Button>
      </DialogFooter>
    </>
  )
}
