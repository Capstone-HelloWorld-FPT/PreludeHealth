import { useState } from "react"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { stageLabels } from "../../labels"
import type { WaitingStage } from "../../types"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"

export function StageDecision({
  stage,
  onDone,
}: {
  stage: WaitingStage
  onDone: () => void
}) {
  const [reason, setReason] = useState("")
  const decide = useChange({ success: "Your decision is saved.", onDone })

  return (
    <>
      <dl className="space-y-3">
        <Fact label="Proposed stage">{stageLabels[stage.clinical_stage]}</Fact>
        <Fact label="Examined by">
          {stage.proposed_by.full_name}, {formatMoment(stage.proposed_at)}
        </Fact>
        {stage.reason && <Fact label="Note">{stage.reason}</Fact>}
      </dl>
      <p className="text-muted-foreground">
        Confirming it checks the roadmap&apos;s exercises again, and may lock
        some of them.
      </p>
      <TextField
        label="Reason"
        hint="Needed to reject."
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Confirm"
        reason={reason}
        isPending={decide.isPending}
        onDecide={(confirmed) =>
          decide.mutate({
            method: "PUT",
            path: `/api/examinations/${stage.examination_id}/clinical-stage`,
            body: { confirmed, reason: reason.trim() || undefined },
          })
        }
      />
    </>
  )
}
