import { useState } from "react"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { symptomLabels } from "../../labels"
import type { UnwellAlert } from "../../types"
import { CallEmergency } from "../unwell"
import { Fact, FormError, TextField } from "./parts"

export function AlertForm({
  alert,
  onDone,
}: {
  alert: UnwellAlert
  onDone: () => void
}) {
  const [outcome, setOutcome] = useState("")
  const [isFalseAlarm, setIsFalseAlarm] = useState(false)
  const close = useChange({
    success: "Saved. They may exercise again.",
    onDone,
  })
  const isUrgent = alert.level === "urgent"

  return (
    <>
      {isUrgent && <CallEmergency />}
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Symptoms">
          {alert.symptoms.map((it) => symptomLabels[it]).join("\n")}
        </Fact>
        <Fact label="Reported">
          {alert.reported_by.full_name}, {formatMoment(alert.reported_at)}
        </Fact>
        <Fact label="Phone">
          {alert.phone ? (
            <a className="hover:underline" href={`tel:${alert.phone}`}>
              {alert.phone}
            </a>
          ) : (
            "None"
          )}
        </Fact>
        {alert.note && <Fact label="Note">{alert.note}</Fact>}
      </dl>
      {alert.may_close ? (
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            close.mutate({
              method: "PUT",
              path: `/api/alerts/${alert.id}/closure`,
              body: { outcome: outcome.trim(), is_false_alarm: isFalseAlarm },
            })
          }}
        >
          <TextField
            label="What you found and did"
            hint={
              isUrgent
                ? "After an urgent report, examine them before closing it."
                : undefined
            }
            value={outcome}
            onChange={setOutcome}
          />
          <label className="flex cursor-pointer items-center gap-3 text-sm">
            <Checkbox
              checked={isFalseAlarm}
              onCheckedChange={setIsFalseAlarm}
            />
            It was a false alarm
          </label>
          <FormError error={close.error} />
          <DialogFooter>
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <Link
                  to="/patients/$patientId"
                  params={{ patientId: alert.patient.id }}
                />
              }
            >
              Open the patient
            </Button>
            <Button type="submit" disabled={close.isPending || !outcome.trim()}>
              Allow exercises again
            </Button>
          </DialogFooter>
        </form>
      ) : (
        <p className="text-muted-foreground">
          Their exercises are stopped until the main doctor closes this.
        </p>
      )}
    </>
  )
}
