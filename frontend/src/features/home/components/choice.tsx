import { useId } from "react"

import { cn } from "@/lib/utils"

/** A few answers side by side, of which one may be picked. */
export function Choice<TValue extends string>({
  label,
  hint,
  options,
  value,
  required = false,
  isStacked = false,
  onChange,
}: {
  label: string
  hint?: string
  options: Record<TValue, string>
  value: TValue | null
  required?: boolean
  isStacked?: boolean
  onChange: (value: TValue) => void
}) {
  const id = useId()
  return (
    <div
      role="radiogroup"
      aria-labelledby={id}
      className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-1.5 text-sm"
    >
      <span id={id}>
        {label}
        {hint && <span className="text-muted-foreground"> · {hint}</span>}
      </span>
      <span
        className={cn(
          "flex flex-wrap rounded-lg bg-muted/70 p-0.5",
          isStacked && "w-full flex-col"
        )}
      >
        {(Object.entries(options) as Array<[TValue, string]>).map(
          ([option, text]) => (
            <label
              key={option}
              className={cn(
                "relative flex min-h-7 cursor-pointer items-center rounded-md px-3 text-muted-foreground hover:text-foreground has-checked:bg-background has-checked:font-medium has-checked:text-foreground has-checked:shadow-xs has-focus-visible:ring-3 has-focus-visible:ring-ring/50",
                isStacked ? "py-1" : "whitespace-nowrap"
              )}
            >
              <input
                type="radio"
                name={id}
                required={required}
                className="absolute inset-0 cursor-pointer opacity-0"
                checked={value === option}
                onChange={() => onChange(option)}
              />
              {text}
            </label>
          )
        )}
      </span>
    </div>
  )
}
