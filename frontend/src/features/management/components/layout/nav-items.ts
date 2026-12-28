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
    label: "Không gian làm việc",
    items: [
      { to: "/management", label: "Tổng quan", icon: LayoutDashboardIcon },
      {
        to: "/management/documents",
        label: "Tài liệu",
        icon: FileTextIcon,
      },
    ],
  },
  {
    label: "Quản trị",
    items: [
      {
        to: "/management/users",
        label: "Người dùng",
        icon: UsersIcon,
        pendingBadge: true,
      },
      { to: "/management/roles", label: "Vai trò", icon: ShieldCheckIcon },
      {
        to: "/management/permissions",
        label: "Quyền",
        icon: KeyRoundIcon,
      },
      {
        to: "/management/audit-logs",
        label: "Nhật ký hoạt động",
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
