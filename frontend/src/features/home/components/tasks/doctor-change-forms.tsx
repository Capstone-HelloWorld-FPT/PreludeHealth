import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { useCurrentUser } from "@/features/auth"

import { homeQueries, useChange } from "../../api/home"
import type { DoctorChange } from "../../types"
import { DecisionFooter, Fact, FormError, Loaded, TextField } from "./parts"

export function HandoverForm({
  change,
  onDone,
}: {
  change: DoctorChange
  onDone?: () => void
}) {
  const [note, setNote] = useState("")
  const save = useChange({ success: "Handover saved.", onDone })

  return (
    <>
      <TextField
        label={`What ${change.to.full_name} needs to know`}
        hint="The change can be approved only once this is written."
        value={note}
        onChange={setNote}
      />
      <FormError error={save.error} />
      <DialogFooter>
        <Button
          disabled={save.isPending || !note.trim()}
          onClick={() =>
            save.mutate({
              method: "PUT",
              path: `/api/assignment-requests/${change.id}/handover`,
              body: { handover_note: note.trim() },
            })
          }
        >
          Save the handover
        </Button>
      </DialogFooter>
    </>
  )
}

export function ChangeDecision({
  change,
  onDone,
}: {
  change: DoctorChange
  onDone: () => void
}) {
  const { data: user } = useCurrentUser()
  const detail = useQuery(homeQueries.doctorChange(change.id))
  const [reason, setReason] = useState("")
  const decide = useChange({ success: "Your decision is saved.", onDone })
  const isInvolved = [change.from, change.to, change.requested_by].some(
    (person) => person.id === user?.id
  )

  return (
    <>
      <dl className="space-y-3">
        <Fact label="Change">
          {change.from.full_name} → {change.to.full_name}
        </Fact>
        <Fact label={`Why ${change.requested_by.full_name} asks`}>
          {change.reason}
        </Fact>
      </dl>
      <Loaded query={detail}>
        {({ handover_note, has_from_left }) =>
          handover_note ? (
            <dl>
              <Fact label="Handover">{handover_note}</Fact>
            </dl>
          ) : has_from_left ? (
            <HandoverForm change={change} />
          ) : (
            <p className="text-muted-foreground">
              {change.from.full_name} hasn&apos;t written the handover yet, so
              you can&apos;t approve this.
            </p>
          )
        }
      </Loaded>
      <TextField
        label="Reason for your decision"
        hint={
          isInvolved
            ? "Needed because you are involved in this request. You can decide it only when nobody else may."
            : "Needed to reject."
        }
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Approve"
        reason={reason}
        isPending={decide.isPending}
        cannotAccept={
          !detail.data?.handover_note || (isInvolved && !reason.trim())
        }
        onDecide={(approved) =>
          decide.mutate({
            method: "PUT",
            path: `/api/assignment-requests/${change.id}/decision`,
            body: { approved, reason: reason.trim() || undefined },
          })
        }
      />
    </>
  )
}
