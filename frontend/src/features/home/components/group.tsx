import { useId } from "react"
import type { ReactNode } from "react"

import { cn } from "@/lib/utils"

/** A list under a quiet bar that names and counts it. */
export function Group({
  title,
  count,
  actions,
  children,
}: {
  title: string
  count?: number
  actions?: ReactNode
  children: ReactNode
}) {
  const id = useId()
  return (
    <section aria-labelledby={id} className="mt-8">
      <div className="flex min-h-9 flex-wrap items-center gap-x-2 gap-y-1 rounded-lg bg-muted/70 px-3 py-1">
        <h2 id={id} className="text-sm font-medium">
          {title}
        </h2>
        {count !== undefined && (
          <span className="text-sm text-muted-foreground tabular-nums">
            {count}
          </span>
        )}
        <div className="ml-auto flex flex-wrap items-center gap-1">
          {actions}
        </div>
      </div>
      {children}
    </section>
  )
}

/** One line of text where a list has something to say instead of its rows. */
export function GroupNote({
  isAlert = false,
  action,
  children,
}: {
  isAlert?: boolean
  action?: ReactNode
  children: ReactNode
}) {
  return (
    <div className="flex min-h-11 items-center justify-between gap-4 px-3 py-1.5 text-sm">
      <p
        role={isAlert ? "alert" : undefined}
        className={cn("min-w-0", !isAlert && "text-muted-foreground")}
      >
        {children}
      </p>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  )
}
