import { useId, useState } from "react"

import { Checkbox } from "@/components/ui/checkbox"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { useChange } from "../../api/home"
import { stageLabels } from "../../labels"
import type { ClinicalStage, Proposal } from "../../types"
import { Labelled } from "../labelled"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"

const actionLabels: Record<Proposal["changes"][number]["action"], string> = {
  add: "Add",
  remove: "Remove",
  reduce_dose: "Reduce the dose of",
  change: "Change",
}

export function ProposalDecision({
  proposal,
  onDone,
}: {
  proposal: Proposal
  onDone: () => void
}) {
  const id = useId()
  const isStage = proposal.kind === "clinical_stage"
  const [reason, setReason] = useState("")
  const [stage, setStage] = useState(proposal.target_stage)
  const [chosen, setChosen] = useState(
    proposal.changes.map((change) => change.technique_id)
  )
  const decide = useChange({ success: "Your decision is saved.", onDone })
  const isOtherStage = isStage && stage !== proposal.target_stage

  return (
    <>
      <dl className="space-y-3">
        <Fact label={`Why ${proposal.sent_by.full_name} proposes it`}>
          {proposal.reason}
        </Fact>
      </dl>
      {proposal.is_for_earlier_version && (
        <p className="font-medium">
          The roadmap has changed since this was written.
        </p>
      )}

      {isStage ? (
        <Labelled
          label="New clinical stage"
          htmlFor={id}
          hint={isOtherStage ? "Another stage needs a reason." : undefined}
        >
          <NativeSelect
            id={id}
            className="w-full"
            value={stage ?? ""}
            onChange={(event) => setStage(event.target.value as ClinicalStage)}
          >
            {Object.entries(stageLabels).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {label}
                {value === proposal.target_stage && " (proposed)"}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      ) : (
        <fieldset className="space-y-3">
          <legend className="mb-2 text-xs text-muted-foreground">
            Changes to accept. They go into a new draft, and the roadmap in use
            stays until you approve it.
          </legend>
          {proposal.changes.map((change) => (
            <label
              key={change.technique_id}
              className="flex cursor-pointer items-start gap-3"
            >
              <Checkbox
                className="mt-0.5"
                checked={chosen.includes(change.technique_id)}
                onCheckedChange={(isChecked) =>
                  setChosen(
                    isChecked
                      ? [...chosen, change.technique_id]
                      : chosen.filter((it) => it !== change.technique_id)
                  )
                }
              />
              <span>
                {actionLabels[change.action]}{" "}
                <strong className="font-medium">{change.name}</strong>
                {change.note && (
                  <span className="block text-muted-foreground">
                    {change.note}
                  </span>
                )}
              </span>
            </label>
          ))}
        </fieldset>
      )}

      <TextField
        label="Reason"
        hint="Needed to reject."
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Accept"
        reason={reason}
        isPending={decide.isPending}
        cannotAccept={
          isStage ? isOtherStage && !reason.trim() : chosen.length === 0
        }
        onDecide={(accepted) =>
          decide.mutate({
            method: "PUT",
            path: `/api/proposals/${proposal.id}/decision`,
            body: {
              accepted,
              reason: reason.trim() || undefined,
              ...(accepted && isStage && { target_stage: stage }),
              ...(accepted && !isStage && { accepted_technique_ids: chosen }),
            },
          })
        }
      />
    </>
  )
}
