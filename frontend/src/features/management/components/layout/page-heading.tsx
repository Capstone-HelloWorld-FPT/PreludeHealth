import { useLocation } from "@tanstack/react-router"

import { allNavItems, isNavActive } from "./nav-items"

/** The page's heading, for screen readers only: the active sidebar item already shows it. */
export function PageHeading() {
  const { pathname } = useLocation()
  const current = allNavItems.find(({ to }) => isNavActive(to, pathname))

  return <h1 className="sr-only">{current?.label ?? "Management"}</h1>
}
