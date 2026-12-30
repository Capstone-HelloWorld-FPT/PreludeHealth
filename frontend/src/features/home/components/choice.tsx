import { useId, useState } from "react"

import { cn } from "@/lib/utils"

import { useFieldCheck } from "../field-check"
import { FieldError } from "./field-error"

/** A few answers side by side, of which one may be picked. */
export function Choice<TValue extends string>({
  label,
  hint,
  options,
  value,
  required = false,
  isStacked = false,
  name,
  error,
  refusal,
  onChange,
}: {
  label: string
  hint?: string
  options: Record<TValue, string>
  value: TValue | null
  required?: boolean
  isStacked?: boolean
  name?: string
  error?: string
  refusal?: string
  onChange: (value: TValue) => void
}) {
  const id = useId()
  const check = useFieldCheck(error)
  const [wasTried, setWasTried] = useState(false)
  const shownRefusal = wasTried ? refusal : undefined
  return (
    <div
      role="radiogroup"
      aria-labelledby={id}
      aria-invalid={check.isWrong || Boolean(shownRefusal) || undefined}
      aria-describedby={shownRefusal ? `${id}-refusal` : check.errorId}
      data-field
      {...check.events}
      {...(refusal && { onInvalidCapture: () => setWasTried(true) })}
      className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-1.5 text-sm"
    >
      <span id={id}>
        {label}
        {hint && <span className="text-muted-foreground"> · {hint}</span>}
      </span>
      <span
        className={cn(
          "flex flex-wrap rounded-lg bg-muted/70 p-0.5 has-aria-invalid:ring-1 has-aria-invalid:ring-destructive",
          shownRefusal && "ring-1 ring-destructive",
          isStacked && "w-full flex-col"
        )}
      >
        {(Object.entries(options) as Array<[TValue, string]>).map(
          ([option, text]) => (
            <label
              key={option}
              className={cn(
                "relative flex cursor-pointer items-center rounded-md px-3 text-muted-foreground hover:text-foreground has-checked:bg-background has-checked:font-medium has-checked:text-foreground has-checked:shadow-xs has-focus-visible:ring-3 has-focus-visible:ring-ring/50",
                isStacked ? "min-h-10 py-1" : "h-7 whitespace-nowrap"
              )}
            >
              <input
                type="radio"
                name={name ?? id}
                required={required}
                ref={(input) => input?.setCustomValidity(refusal ?? "")}
                className="peer absolute inset-0 cursor-pointer opacity-0"
                checked={value === option}
                onChange={() => onChange(option)}
              />
              {isStacked && (
                <span
                  aria-hidden="true"
                  className="mr-2 size-4 shrink-0 rounded-full border border-muted-foreground bg-background peer-checked:border-[5px] peer-checked:border-primary"
                />
              )}
              {text}
            </label>
          )
        )}
      </span>
      <FieldError
        id={shownRefusal ? `${id}-refusal` : check.errorId}
        className={cn("w-full", !isStacked && "text-right")}
      >
        {shownRefusal ?? check.error}
      </FieldError>
    </div>
  )
}
