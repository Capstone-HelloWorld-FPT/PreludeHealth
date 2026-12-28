import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"

import { homeQueries, useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { callLabels } from "../../labels"
import type { CallTask } from "../../types"
import { FormError, TextField } from "./parts"

export function CallForm({
  call,
  onDone,
}: {
  call: CallTask
  onDone: () => void
}) {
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
      <TextField
        label={
          call.kind === "choose_day"
            ? "Or close the call without an answer"
            : "How did the call go?"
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
              body: { result: result.trim() },
            })
          }
        >
          Close the call
        </Button>
      </DialogFooter>
    </>
  )
}
