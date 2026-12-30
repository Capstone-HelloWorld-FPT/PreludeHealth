import type { ReactNode } from "react"

import { FieldCheck } from "./field-check"

export function StillMissing({
  label,
  error,
  children,
}: {
  label: string
  error: string
  children?: ReactNode
}) {
  return (
    <FieldCheck error={error} className="px-3">
      <input
        required
        aria-label={label}
        tabIndex={-1}
        className="sr-only"
        value=""
        onChange={() => {}}
      />
      {children}
    </FieldCheck>
  )
}
