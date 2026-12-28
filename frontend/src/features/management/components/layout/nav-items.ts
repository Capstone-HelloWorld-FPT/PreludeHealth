import {
  FileTextIcon,
  HistoryIcon,
  KeyRoundIcon,
  LayoutDashboardIcon,
  ShieldCheckIcon,
  UsersIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

export type ManagementPath =
  | "/management"
  | "/management/users"
  | "/management/roles"
  | "/management/permissions"
  | "/management/documents"
  | "/management/audit-logs"

export type NavItem = {
  to: ManagementPath
  label: string
  icon: LucideIcon
  /** Shows the number of accounts still waiting for email verification. */
  pendingBadge?: boolean
}

export type NavSection = { label: string; items: Array<NavItem> }

export const MANAGEMENT_HOME: ManagementPath = "/management"

export const navSections: Array<NavSection> = [
  {
    label: "Workspace",
    items: [
      { to: "/management", label: "Overview", icon: LayoutDashboardIcon },
      {
        to: "/management/documents",
        label: "Documents",
        icon: FileTextIcon,
      },
    ],
  },
  {
    label: "Administration",
    items: [
      {
        to: "/management/users",
        label: "Users",
        icon: UsersIcon,
        pendingBadge: true,
      },
      { to: "/management/roles", label: "Roles", icon: ShieldCheckIcon },
      {
        to: "/management/permissions",
        label: "Permissions",
        icon: KeyRoundIcon,
      },
      {
        to: "/management/audit-logs",
        label: "Audit log",
        icon: HistoryIcon,
      },
    ],
  },
]

export const allNavItems = navSections.flatMap((section) => section.items)

export function isNavActive(to: ManagementPath, pathname: string) {
  const path = pathname.replace(/\/$/, "")
  return to === MANAGEMENT_HOME
    ? path === to
    : path === to || path.startsWith(`${to}/`)
}
