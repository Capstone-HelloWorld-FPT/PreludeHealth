import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { homeQueries, useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { callLabels } from "../../labels"
import type { CallTask } from "../../types"
import { Labelled } from "../labelled"
import { FormError, TextField } from "./parts"

const outcomes = {
  reached: "Spoke with them",
  no_answer: "Nobody answered",
  wrong_number: "Wrong number",
  wants_to_stop: "They want to stop the treatment",
  in_hospital: "They are in hospital",
}
type Outcome = keyof typeof outcomes

export function CallForm({
  call,
  onDone,
}: {
  call: CallTask
  onDone: () => void
}) {
  const id = useId()
  const [outcome, setOutcome] = useState<Outcome>("reached")
  const [result, setResult] = useState("")
  const { data: visit } = useQuery({
    ...homeQueries.visit(call.visit_id ?? ""),
    enabled: call.visit_id !== null,
  })
  const save = useChange({ success: "Call recorded.", onDone })
  const choose = (choice: "keep_day" | "reschedule") =>
    save.mutate({
      method: "PUT",
      path: `/api/visits/${call.visit_id}/patient-choice`,
      body: { choice },
    })

  return (
    <>
      <div className="space-y-1">
        <p>{callLabels[call.kind]}</p>
        {visit?.starts_at && (
          <p className="text-muted-foreground">
            Visit on {formatMoment(visit.starts_at)} with{" "}
            {(visit.covering_doctor ?? visit.doctor).full_name}
          </p>
        )}
      </div>
      {call.kind === "choose_day" && call.visit_id && (
        <div className="flex flex-wrap gap-2">
          <Button disabled={save.isPending} onClick={() => choose("keep_day")}>
            They keep the day
          </Button>
          <Button
            variant="outline"
            disabled={save.isPending}
            onClick={() => choose("reschedule")}
          >
            They want another day
          </Button>
        </div>
      )}
      <Labelled
        label={
          call.kind === "choose_day"
            ? "Or close the call without an answer"
            : "How did the call go?"
        }
        htmlFor={`${id}-outcome`}
      >
        <NativeSelect
          id={`${id}-outcome`}
          className="w-full"
          value={outcome}
          onChange={(event) => setOutcome(event.target.value as Outcome)}
        >
          {Object.entries(outcomes).map(([value, label]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Labelled>
      <TextField
        label="Note"
        hint={
          outcome === "no_answer" || outcome === "wrong_number"
            ? "The call stays on the list, to try again."
            : undefined
        }
        value={result}
        onChange={setResult}
      />
      <FormError error={save.error} />
      <DialogFooter>
        <Button
          disabled={save.isPending || !result.trim()}
          onClick={() =>
            save.mutate({
              method: "PUT",
              path: `/api/call-tasks/${call.id}/result`,
              body: { outcome, result: result.trim() },
            })
          }
        >
          Save the call
        </Button>
      </DialogFooter>
    </>
  )
}
