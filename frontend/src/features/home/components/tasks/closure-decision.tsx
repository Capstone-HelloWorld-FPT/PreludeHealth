import { useState } from "react"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { closeReasonLabels } from "../../labels"
import type { Closure } from "../../types"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"

/** The second side of a treatment that ends early. */
export function ClosureDecision({
  closure,
  onDone,
}: {
  closure: Closure
  onDone: () => void
}) {
  const [note, setNote] = useState("")
  const decide = useChange({ success: "Your decision is saved.", onDone })

  return (
    <>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Reason">{closeReasonLabels[closure.reason]}</Fact>
        <Fact label="Asked by">
          {closure.requested_by.full_name}, {formatMoment(closure.requested_at)}
        </Fact>
        <div className="sm:col-span-2">
          <Fact label="Summary">{closure.summary}</Fact>
        </div>
      </dl>
      <TextField
        label="Note"
        hint="Why, or what the clinic does next. Both answers need it."
        value={note}
        onChange={setNote}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="End the treatment"
        reject="Go on treating"
        reason={note}
        cannotAccept={!note.trim()}
        isPending={decide.isPending}
        onDecide={(isApproved) =>
          decide.mutate({
            method: "PUT",
            path: `/api/episodes/${closure.episode_id}/closure/decision`,
            body: { is_approved: isApproved, note: note.trim() },
          })
        }
      />
    </>
  )
}
