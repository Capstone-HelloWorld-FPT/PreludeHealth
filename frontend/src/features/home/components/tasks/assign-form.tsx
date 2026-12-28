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
  const assign = useChange({ success: "Therapist assigned.", onDone })

  return (
    <>
      <p>
        {skillLabels[order.skill]}
        {order.kind === "assessment" && ", assessment only"}
        {order.session_count !== null && `, ${order.session_count} sessions`}
      </p>
      <Loaded query={candidates}>
        {(list) =>
          list.length === 0 ? (
            <p className="text-muted-foreground">
              No therapist with this skill has a free slot in a confirmed shift.
            </p>
          ) : (
            <fieldset>
              <legend className="text-xs text-muted-foreground">
                Therapists with a free slot
              </legend>
              {list.map(({ therapist, next_slots }) => (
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
                        " (preferred)"}
                    </span>
                    <span className="block text-xs text-muted-foreground">
                      Free{" "}
                      {next_slots
                        .map((slot) => formatMoment(slot.starts_at))
                        .join(" · ")}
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
          Assign
        </Button>
      </DialogFooter>
    </>
  )
}
