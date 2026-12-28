import { useId, useState } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  FormError,
  Labelled,
  clinicToday,
  kindLabels,
  useChange,
} from "@/features/home"

import { openEpisode } from "../api/patients"
import type { FreeSlot, Patient } from "../api/patients"
import { SlotPicker } from "./slot-picker"

const kinds = ["first", "follow_up", "review"] as const

/** Books a free slot of the patient's main doctor. */
export function BookForm({
  patient,
  onDone,
}: {
  patient: Patient
  onDone: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [kind, setKind] = useState<(typeof kinds)[number]>("first")
  const [date, setDate] = useState(clinicToday())
  const [slot, setSlot] = useState<FreeSlot | null>(null)
  const episode = openEpisode(patient)
  const book = useChange({
    success: "Đã đặt lịch khám.",
    onDone,
  })

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        book.mutate({
          method: "POST",
          path: "/api/visits",
          body: {
            client_key: clientKey,
            patient_id: patient.id,
            episode_id: episode?.id,
            kind,
            shift_id: slot?.shift_id,
            starts_at: slot?.starts_at,
          },
        })
      }}
    >
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Loại khám" htmlFor={`${id}-kind`}>
          <NativeSelect
            id={`${id}-kind`}
            className="w-full"
            value={kind}
            onChange={(event) =>
              setKind(event.target.value as (typeof kinds)[number])
            }
          >
            {kinds.map((value) => (
              <NativeSelectOption key={value} value={value}>
                {kindLabels[value]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled label="Ngày" htmlFor={`${id}-date`}>
          <Input
            id={`${id}-date`}
            type="date"
            required
            min={clinicToday()}
            value={date}
            onChange={(event) => {
              setDate(event.target.value)
              setSlot(null)
            }}
          />
        </Labelled>
      </div>
      <SlotPicker
        date={date}
        staff={episode?.doctor ?? undefined}
        value={slot}
        onChange={setSlot}
      />
      <FormError error={book.error} />
      <DialogFooter>
        <Button type="submit" disabled={book.isPending || !slot}>
          Đặt lịch
        </Button>
      </DialogFooter>
    </form>
  )
}
