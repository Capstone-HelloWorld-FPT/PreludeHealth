import { useId, useState } from "react"
import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { useChange } from "../api/home"
import { clinicToday, formatMoment } from "../clinic-time"
import type { Appointment } from "../types"
import { Labelled } from "./labelled"
import { FormError, TextField } from "./tasks/parts"

type Props = { appointment: Appointment; onClose: () => void }

function AppointmentDialog({
  title,
  description,
  onClose,
  children,
}: {
  title: string
  description: string
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent>
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}

export function CancelDialog({ appointment, onClose }: Props) {
  const id = useId()
  const [reason, setReason] = useState("busy")
  const [note, setNote] = useState("")
  const cancel = useChange({
    success: "Your booking is cancelled.",
    onDone: onClose,
  })
  const path =
    appointment.kind === "visit" ? "/api/visits" : "/api/therapy-sessions"

  return (
    <AppointmentDialog
      title="Cancel this booking?"
      description={`${formatMoment(appointment.starts_at)} with ${appointment.staff.full_name}`}
      onClose={onClose}
    >
      <Labelled label="Why" htmlFor={id}>
        <NativeSelect
          id={id}
          className="w-full"
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        >
          <NativeSelectOption value="busy">I am busy</NativeSelectOption>
          <NativeSelectOption value="health">I am unwell</NativeSelectOption>
          <NativeSelectOption value="transport">
            I can&apos;t get there
          </NativeSelectOption>
          <NativeSelectOption value="other">Something else</NativeSelectOption>
        </NativeSelect>
      </Labelled>
      <TextField
        label="Anything to add? (optional)"
        value={note}
        onChange={setNote}
      />
      <FormError error={cancel.error} />
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          Keep it
        </Button>
        <Button
          variant="destructive"
          disabled={cancel.isPending}
          onClick={() =>
            cancel.mutate({
              method: "PUT",
              path: `${path}/${appointment.id}/cancellation`,
              body: { reason, note: note.trim() || undefined },
            })
          }
        >
          Cancel the booking
        </Button>
      </DialogFooter>
    </AppointmentDialog>
  )
}

export function AnotherDayDialog({ appointment, onClose }: Props) {
  const id = useId()
  // The same key when it is sent again, so nobody waits twice.
  const [clientKey] = useState(() => crypto.randomUUID())
  const [from, setFrom] = useState(clinicToday())
  const [until, setUntil] = useState("")
  const ask = useChange({
    success: "The clinic phones you when a slot is free.",
    onDone: onClose,
  })

  return (
    <AppointmentDialog
      title="Ask for another day"
      description="You keep this booking for now. The clinic phones you when a slot is free on the days you choose."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Labelled label="From" htmlFor={`${id}-from`}>
          <Input
            id={`${id}-from`}
            type="date"
            min={clinicToday()}
            value={from}
            onChange={(event) => setFrom(event.target.value)}
          />
        </Labelled>
        <Labelled label="Until" htmlFor={`${id}-until`}>
          <Input
            id={`${id}-until`}
            type="date"
            min={from}
            value={until}
            onChange={(event) => setUntil(event.target.value)}
          />
        </Labelled>
      </div>
      <FormError error={ask.error} />
      <DialogFooter>
        <Button
          disabled={ask.isPending || !from || !until || until < from}
          onClick={() =>
            ask.mutate({
              method: "POST",
              path: "/api/slot-waitlist",
              body: {
                client_key: clientKey,
                patient_id: appointment.patient.id,
                kind: appointment.kind,
                wanted_from: from,
                wanted_until: until,
              },
            })
          }
        >
          Ask the clinic
        </Button>
      </DialogFooter>
    </AppointmentDialog>
  )
}
