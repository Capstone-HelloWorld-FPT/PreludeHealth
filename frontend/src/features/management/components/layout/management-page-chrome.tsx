import { useLocation } from "@tanstack/react-router"

import { SidebarTrigger, useSidebar } from "@/components/ui/sidebar"

import { allNavItems, isNavActive } from "./nav-items"

/** The page's heading, for screen readers only: the active sidebar item already shows it. */
export function PageHeading() {
  const { pathname } = useLocation()
  const current = allNavItems.find(({ to }) => isNavActive(to, pathname))

  return <h1 className="sr-only">{current?.label ?? "Management"}</h1>
}

// Without a header bar, this is the way back to a closed sidebar (besides Ctrl/⌘ + B)...
export function SidebarReopen() {
  const { state, isMobile } = useSidebar()
  if (!isMobile && state === "expanded") return null

  return (
    <SidebarTrigger
      aria-label="Open sidebar"
      variant="outline"
      className="fixed bottom-4 left-4 z-20 bg-background shadow-md"
    />
  )
}
