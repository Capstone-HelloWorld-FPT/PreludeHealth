import {
  BookOpenIcon,
  HistoryIcon,
  KeyRoundIcon,
  LayoutDashboardIcon,
  MessageCircleQuestionMarkIcon,
  ShieldCheckIcon,
  UsersIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

export type ManagementPath =
  | "/management"
  | "/management/users"
  | "/management/roles"
  | "/management/permissions"
  | "/management/guidelines"
  | "/management/ask"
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
    label: "General",
    items: [
      { to: "/management", label: "Overview", icon: LayoutDashboardIcon },
      {
        to: "/management/users",
        label: "Users",
        icon: UsersIcon,
        pendingBadge: true,
      },
    ],
  },
  {
    label: "Library",
    items: [
      {
        to: "/management/guidelines",
        label: "Guidelines",
        icon: BookOpenIcon,
      },
      {
        to: "/management/ask",
        label: "Ask",
        icon: MessageCircleQuestionMarkIcon,
      },
    ],
  },
  {
    label: "Access control",
    items: [
      { to: "/management/roles", label: "Roles", icon: ShieldCheckIcon },
      {
        to: "/management/permissions",
        label: "Permissions",
        icon: KeyRoundIcon,
      },
    ],
  },
  {
    label: "System",
    items: [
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
