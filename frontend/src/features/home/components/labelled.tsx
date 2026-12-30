import type { ReactNode } from "react"

import { useFieldCheck } from "../field-check"
import { FieldError } from "./field-error"

/** A field with its label above. */
export function Labelled({
  label,
  htmlFor,
  hint,
  error,
  children,
}: {
  label: string
  htmlFor: string
  hint?: string
  error?: string
  children: ReactNode
}) {
  const check = useFieldCheck(error)
  return (
    <div data-field className="min-w-0 space-y-1" {...check.events}>
      <label
        htmlFor={htmlFor}
        className="block px-1 text-xs text-muted-foreground"
      >
        {label}
      </label>
      {children}
      <FieldError id={check.errorId}>{check.error}</FieldError>
      {hint && <p className="px-1 text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}
