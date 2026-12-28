import { useId, useState } from "react"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  FormError,
  Labelled,
  ageOf,
  clinicToday,
  useChange,
} from "@/features/home"

import type { Patient } from "../api/patients"

/** Registers a patient, or corrects the details of one. */
export function DetailsForm({
  patient,
  onDone,
}: {
  patient?: Patient
  onDone: (patient: Patient) => void
}) {
  const id = useId()
  // The same key when it is sent again, so nobody is registered twice.
  const [clientKey] = useState(() => crypto.randomUUID())
  const [form, setForm] = useState({
    first_name: patient?.first_name ?? "",
    middle_name: patient?.middle_name ?? "",
    last_name: patient?.last_name ?? "",
    date_of_birth: patient?.date_of_birth ?? "",
    biological_sex: patient?.biological_sex ?? "",
    phone: patient?.phone ?? "",
    contact_name: patient?.contact_name ?? "",
    account_email: "",
  })
  const [hasSigner, setHasSigner] = useState(Boolean(patient?.contact_name))
  const [usesApp, setUsesApp] = useState(patient?.uses_app ?? false)
  const save = useChange<{ patient: Patient }>({
    success: patient ? "Saved." : "Patient registered.",
    onDone: (answer) => onDone(answer.patient),
  })

  const isMinor = form.date_of_birth !== "" && ageOf(form.date_of_birth) < 18
  const needsSigner = hasSigner || isMinor
  const field = (name: keyof typeof form) => ({
    id: `${id}-${name}`,
    value: form[name],
    onChange: (event: { target: { value: string } }) =>
      setForm({ ...form, [name]: event.target.value }),
  })
  const label = (name: keyof typeof form) => `${id}-${name}`

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        const body = {
          ...form,
          middle_name: form.middle_name || null,
          phone: form.phone || null,
          contact_name: needsSigner ? form.contact_name : null,
          uses_app: usesApp,
          account_email: (usesApp && form.account_email) || null,
        }
        save.mutate(
          patient
            ? { method: "PUT", path: `/api/patients/${patient.id}`, body }
            : {
                method: "POST",
                path: "/api/patients",
                body: { ...body, client_key: clientKey },
              }
        )
      }}
    >
      <div className="grid gap-4 sm:grid-cols-3">
        <Labelled label="Last name" htmlFor={label("last_name")}>
          <Input {...field("last_name")} required maxLength={100} />
        </Labelled>
        <Labelled label="Middle name" htmlFor={label("middle_name")}>
          <Input {...field("middle_name")} maxLength={100} />
        </Labelled>
        <Labelled label="First name" htmlFor={label("first_name")}>
          <Input {...field("first_name")} required maxLength={100} />
        </Labelled>
        <Labelled label="Date of birth" htmlFor={label("date_of_birth")}>
          <Input
            {...field("date_of_birth")}
            type="date"
            required
            min="1900-01-01"
            max={clinicToday()}
          />
        </Labelled>
        <Labelled label="Sex" htmlFor={label("biological_sex")}>
          <NativeSelect
            {...field("biological_sex")}
            required
            className="w-full"
          >
            <NativeSelectOption value="" disabled>
              Choose
            </NativeSelectOption>
            <NativeSelectOption value="female">Female</NativeSelectOption>
            <NativeSelectOption value="male">Male</NativeSelectOption>
            <NativeSelectOption value="intersex">Intersex</NativeSelectOption>
          </NativeSelect>
        </Labelled>
        <Labelled label="Phone" htmlFor={label("phone")}>
          <Input {...field("phone")} type="tel" maxLength={20} />
        </Labelled>
      </div>

      <div className="space-y-3">
        <Tick checked={needsSigner} disabled={isMinor} onChange={setHasSigner}>
          A relative signs for them for now
        </Tick>
        {needsSigner && (
          <Labelled label="Relative's name" htmlFor={label("contact_name")}>
            <Input {...field("contact_name")} required maxLength={200} />
          </Labelled>
        )}
        <Tick checked={usesApp} onChange={setUsesApp}>
          They agreed to use the application
        </Tick>
        {usesApp && !patient?.has_account && (
          <Labelled
            label="Email of their account (optional)"
            htmlFor={label("account_email")}
            hint="Until it is linked, the reception phones them."
          >
            <Input {...field("account_email")} type="email" maxLength={255} />
          </Labelled>
        )}
      </div>

      <FormError error={save.error} />
      <DialogFooter>
        <Button type="submit" disabled={save.isPending}>
          {patient ? "Save" : "Register"}
        </Button>
      </DialogFooter>
    </form>
  )
}

function Tick({
  checked,
  disabled,
  onChange,
  children,
}: {
  checked: boolean
  disabled?: boolean
  onChange: (isTicked: boolean) => void
  children: string
}) {
  return (
    <label className="flex cursor-pointer items-center gap-3 px-1 text-sm">
      <Checkbox
        checked={checked}
        disabled={disabled}
        onCheckedChange={onChange}
      />
      {children}
    </label>
  )
}
