import type { ReactNode } from "react"

import { Checkbox } from "@/components/ui/checkbox"
import { cn } from "@/lib/utils"

import { useFieldCheck } from "../field-check"
import { FieldError } from "./field-error"

export function TickField({
  checked,
  onChange,
  error,
  className,
  children,
}: {
  checked: boolean
  onChange: (checked: boolean) => void
  error: string
  className?: string
  children: ReactNode
}) {
  const check = useFieldCheck(error)
  return (
    <div data-field className={cn("px-1", className)} {...check.events}>
      <label className="flex cursor-pointer items-center gap-3 text-sm">
        <Checkbox
          required
          checked={checked}
          aria-invalid={check.isWrong || undefined}
          aria-describedby={check.errorId}
          onCheckedChange={onChange}
        />
        {children}
      </label>
      <FieldError id={check.errorId}>{check.error}</FieldError>
    </div>
  )
}
