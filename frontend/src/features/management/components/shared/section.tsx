import type { ReactNode } from "react"

/** A titled block inside a sheet. */
export function SheetSection({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: ReactNode
}) {
  return (
    <section className="space-y-3">
      <div>
        <h3 className="text-sm font-semibold">{title}</h3>
        {description && (
          <p className="text-xs text-muted-foreground">{description}</p>
        )}
      </div>
      {children}
    </section>
  )
}

/**
 * The scrolling part of a sheet. Its own opaque background lets Chrome scroll
 * it on the compositor instead of redoing layers on every frame.
 */
export function SheetBody({ children }: { children: ReactNode }) {
  return (
    <div className="min-h-0 flex-1 space-y-8 overflow-y-auto overscroll-contain bg-popover p-4">
      {children}
    </div>
  )
}
