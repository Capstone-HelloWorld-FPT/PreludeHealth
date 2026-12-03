import type { ReactNode } from "react"

/** One line of the settings list: a label on the left, its control on the right. */
export function SettingsRow({
  label,
  htmlFor,
  children,
}: {
  label: string
  htmlFor?: string
  children: ReactNode
}) {
  const Label = htmlFor ? "label" : "p"

  return (
    <div className="grid gap-3 border-b py-8 last:border-b-0 sm:grid-cols-[11rem_1fr] sm:gap-6">
      <Label htmlFor={htmlFor} className="pt-2 text-sm font-medium">
        {label}
      </Label>
      <div className="min-w-0">{children}</div>
    </div>
  )
}
