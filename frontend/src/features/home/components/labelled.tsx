import type { ReactNode } from "react"

/** A field with its label above. */
export function Labelled({
  label,
  htmlFor,
  hint,
  children,
}: {
  label: string
  htmlFor: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div className="min-w-0 space-y-1">
      <label
        htmlFor={htmlFor}
        className="block px-1 text-xs text-muted-foreground"
      >
        {label}
      </label>
      {children}
      {hint && <p className="px-1 text-xs text-muted-foreground">{hint}</p>}
    </div>
  )
}
