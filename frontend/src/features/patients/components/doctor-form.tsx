import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { FormError, Labelled, Loaded, useChange } from "@/features/home"

import { patientQueries } from "../api/patients"
import type { Patient } from "../api/patients"

/** Starts the treatment with a main doctor who has room. */
export function DoctorForm({
  patient,
  onDone,
}: {
  patient: Patient
  onDone: (patient: Patient) => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [doctorId, setDoctorId] = useState<number | null>(null)
  const [code, setCode] = useState("")
  const doctors = useQuery(patientQueries.doctors())
  const start = useChange<{ patient: Patient }>({
    success: "Đã bắt đầu đợt điều trị.",
    onDone: (answer) => onDone(answer.patient),
  })

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        start.mutate({
          method: "POST",
          path: `/api/patients/${patient.id}/episodes`,
          body: {
            client_key: clientKey,
            doctor_id: doctorId,
            condition_code: code.trim().toUpperCase(),
          },
        })
      }}
    >
      <Loaded query={doctors}>
        {(list) =>
          list.length === 0 ? (
            <p className="text-muted-foreground">Phòng khám chưa có bác sĩ.</p>
          ) : (
            <fieldset>
              <legend className="sr-only">Bác sĩ</legend>
              {list.map((doctor) => {
                const isFull = doctor.patients >= doctor.max_patients
                return (
                  <label
                    key={doctor.id}
                    className="flex h-11 cursor-pointer items-center gap-3 rounded-lg px-2 text-sm hover:bg-muted/50 has-disabled:cursor-default has-disabled:opacity-50"
                  >
                    <input
                      type="radio"
                      name={id}
                      required
                      className="accent-lagoon"
                      disabled={isFull}
                      checked={doctorId === doctor.id}
                      onChange={() => setDoctorId(doctor.id)}
                    />
                    <span className="min-w-0 flex-1 truncate font-medium">
                      {doctor.full_name}
                    </span>
                    {doctor.is_working && (
                      <span className="text-lagoon">Đang trực</span>
                    )}
                    <span className="text-muted-foreground tabular-nums">
                      {doctor.patients}/{doctor.max_patients}
                    </span>
                  </label>
                )
              })}
            </fieldset>
          )
        }
      </Loaded>
      <Labelled
        label="Mã chẩn đoán trên giấy chuyển tuyến (ICD-10)"
        htmlFor={`${id}-code`}
      >
        <Input
          id={`${id}-code`}
          required
          placeholder="I63"
          className="sm:w-40"
          pattern="[A-Za-z][0-9]{2}(\.[0-9]{1,2})?"
          title="Một chữ cái và hai chữ số, ví dụ I63 hoặc I63.9"
          value={code}
          onChange={(event) => setCode(event.target.value)}
        />
      </Labelled>
      <FormError error={start.error} />
      <DialogFooter>
        <Button type="submit" disabled={start.isPending || doctorId === null}>
          Bắt đầu điều trị
        </Button>
      </DialogFooter>
    </form>
  )
}
