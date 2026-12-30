import { useDeferredValue, useId, useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { FormError, Labelled, formatBirthDate } from "@/features/home"

import { patientQueries } from "../api/patients"
import type { Patient } from "../api/patients"

const SHOWN = 5

export function PatientPicker({
  label,
  value,
  error,
  onChange,
}: {
  label: string
  error?: string
  value: Patient | null
  onChange: (patient: Patient | null) => void
}) {
  const id = useId()
  const [search, setSearch] = useState("")
  const asked = useDeferredValue(search.trim())
  const query = useInfiniteQuery({
    ...patientQueries.list(asked),
    enabled: asked !== "" && value === null,
  })

  if (value) {
    return (
      <p className="flex items-center justify-between gap-3 px-1">
        <span>
          {label}: {value.full_name}
        </span>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => onChange(null)}
        >
          Bỏ chọn
        </Button>
      </p>
    )
  }

  return (
    <div>
      <Labelled label={label} htmlFor={id} error={error}>
        <Input
          id={id}
          ref={(input) => input?.setCustomValidity(error ? "unchosen" : "")}
          type="search"
          required={Boolean(error)}
          placeholder="Tên hoặc số điện thoại"
          value={search}
          onChange={(event) => setSearch(event.target.value)}
        />
      </Labelled>
      <FormError error={query.error} />
      {asked && (
        <ul>
          {query.data?.pages[0].patients.slice(0, SHOWN).map((patient) => (
            <li key={patient.id}>
              <Button
                type="button"
                variant="ghost"
                className="w-full justify-start"
                onClick={() => onChange(patient)}
              >
                {patient.full_name}
                {patient.date_of_birth &&
                  `, sinh ${formatBirthDate(patient.date_of_birth)}`}
              </Button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
