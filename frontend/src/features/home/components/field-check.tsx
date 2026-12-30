import type { ComponentProps } from "react"

import { useFieldCheck } from "../field-check"
import { FieldError } from "./field-error"

export function FieldCheck({
  error,
  children,
  ...props
}: ComponentProps<"div"> & { error: string }) {
  const check = useFieldCheck(error)
  return (
    <div data-field {...props} {...check.events}>
      {children}
      <FieldError id={check.errorId} className="w-full text-right">
        {check.error}
      </FieldError>
    </div>
  )
}
