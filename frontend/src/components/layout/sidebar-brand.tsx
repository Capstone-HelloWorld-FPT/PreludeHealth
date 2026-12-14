import { Link } from "@tanstack/react-router"
import type { LinkProps } from "@tanstack/react-router"

import { PreludeWordmark, StrideSymbol } from "@/components/layout/wordmark"
import { useSidebar } from "@/components/ui/sidebar"

/** The logo and the area's name, linked to the area's home. */
export function SidebarBrand({
  to,
  label,
}: {
  to: LinkProps["to"]
  label: string
}) {
  const { setOpenMobile } = useSidebar()

  return (
    <Link
      to={to}
      onClick={() => setOpenMobile(false)}
      aria-label={`Prelude ${label}`}
      className="flex min-w-0 items-center gap-2 rounded-xl px-1 py-0.5 text-ink outline-none focus-visible:ring-3 focus-visible:ring-sidebar-ring"
    >
      <StrideSymbol className="size-6 shrink-0" />
      <PreludeWordmark className="h-[11px] w-auto shrink-0" />
      <span className="truncate text-sm font-semibold">{label}</span>
    </Link>
  )
}
