import { cn } from "@/lib/utils"

export function FieldError({
  id,
  className,
  children,
}: {
  id?: string
  className?: string
  children?: string
}) {
  if (!children) return null
  return (
    <p id={id} className={cn("px-1 text-xs text-destructive", className)}>
      {children}
    </p>
  )
}
