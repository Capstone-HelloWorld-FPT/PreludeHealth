import { Link } from "@tanstack/react-router"
import type { LinkProps } from "@tanstack/react-router"
import {
  BookOpenTextIcon,
  CalendarClockIcon,
  DatabaseIcon,
  HouseIcon,
  LayoutDashboardIcon,
  MessageSquareWarningIcon,
  SlidersHorizontalIcon,
  UsersIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

import { PreludeWordmark, StrideSymbol } from "@/components/layout/wordmark"
import { Button } from "@/components/ui/button"
import { AccountDropdown } from "@/features/account"
import { AccountAvatar } from "@/features/auth"
import type { AuthUser } from "@/features/auth"
import { cn } from "@/lib/utils"

import { clinicToday, formatDay, greeting } from "../clinic-time"
import { useNow } from "../hooks/use-now"
import { NotificationsMenu } from "./notifications-menu"

type Area = {
  to: LinkProps["to"]
  label: string
  icon: LucideIcon
  /** Any one of these opens it. */
  permissions: Array<string>
}

const areas: Array<Area> = [
  {
    to: "/patients",
    label: "Người bệnh",
    icon: UsersIcon,
    permissions: ["patients.view", "patients.roadmaps.view"],
  },
  {
    to: "/shifts",
    label: "Ca làm việc",
    icon: CalendarClockIcon,
    permissions: [
      "clinic.shifts.manage",
      "appointments.manage",
      "appointments.covers.assign",
      "patients.visits.manage",
      "patients.therapy_sessions.record",
    ],
  },
  {
    to: "/complaints",
    label: "Khiếu nại",
    icon: MessageSquareWarningIcon,
    permissions: [
      "complaints.receive",
      "complaints.manage",
      "complaints.clinical.answer",
      "complaints.head.answer",
    ],
  },
  {
    to: "/data-requests",
    label: "Yêu cầu về dữ liệu",
    icon: DatabaseIcon,
    permissions: [
      "data_requests.receive",
      "data_requests.manage",
      "data_requests.clinical.answer",
      "patients.roadmaps.approve",
    ],
  },
  {
    to: "/clinic",
    label: "Phòng khám",
    icon: SlidersHorizontalIcon,
    permissions: [
      "clinic.settings.manage",
      "clinic.clinical_settings.manage",
      "clinic.head_delegations.manage",
    ],
  },
  {
    to: "/chat",
    label: "Hướng dẫn chuyên môn",
    icon: BookOpenTextIcon,
    permissions: ["guidelines.ask"],
  },
  {
    to: "/management",
    label: "Quản trị",
    icon: LayoutDashboardIcon,
    permissions: [
      "accounts.view",
      "roles.view",
      "guidelines.view",
      "audit_logs.view",
    ],
  },
]

const onBand =
  "text-white hover:bg-white/15 hover:text-white aria-expanded:bg-white/15 aria-expanded:text-white"

/** The coloured band on top: the areas, and the page's title or the greeting. */
export function HomeHeader({
  user,
  permissions,
  title,
}: {
  user: AuthUser
  permissions: Array<string>
  title?: string
}) {
  const now = useNow()
  const open = areas.filter((area) =>
    area.permissions.some((node) => permissions.includes(node))
  )

  return (
    <header className="text-white bg-lagoon-wash">
      <div
        className={cn(
          "mx-auto max-w-4xl px-6 pt-3 sm:px-9 sm:pt-5",
          title ? "pb-8 sm:pb-10" : "pb-20 sm:pb-28"
        )}
      >
        <div className="flex items-center gap-1">
          <Link
            to="/"
            aria-label="Prelude"
            className="mr-auto flex items-center gap-2.5 rounded-sm outline-none focus-visible:ring-3 focus-visible:ring-white/60"
          >
            <StrideSymbol className="size-7" />
            <PreludeWordmark className="h-[13px] w-auto" />
          </Link>
          <NotificationsMenu triggerClassName={onBand} />
          <AccountDropdown
            user={user}
            trigger={
              <Button variant="ghost" className={`h-10 px-2 ${onBand}`} />
            }
          >
            <AccountAvatar
              user={user}
              className="size-7 rounded-full ring-2 ring-white"
            />
            <span className="hidden max-w-40 truncate sm:block">
              {user.first_name}
            </span>
          </AccountDropdown>
        </div>

        {open.length > 0 && (
          <nav
            aria-label="Điều hướng chính"
            className="-mx-6 mt-2 [scrollbar-width:none] overflow-x-auto px-3 sm:-mx-9 sm:px-5"
          >
            <ul className="flex gap-1 py-1 sm:flex-wrap">
              <li>
                <Pill to="/home" label="Trang chủ" icon={HouseIcon} />
              </li>
              {open.map((area) => (
                <li key={area.label}>
                  <Pill {...area} />
                </li>
              ))}
            </ul>
          </nav>
        )}

        {title ? (
          <h1 className="mt-8 text-3xl font-semibold tracking-tight sm:mt-12 sm:text-4xl">
            {title}
          </h1>
        ) : (
          <>
            <h1 className="mt-12 text-3xl font-semibold tracking-tight text-balance sm:mt-20 sm:text-5xl">
              {greeting(user.first_name, now)}
            </h1>
            <p className="mt-2 sm:mt-3 sm:text-lg">
              {formatDay(clinicToday())}
            </p>
          </>
        )}
      </div>
    </header>
  )
}

function Pill({ to, label, icon: Icon }: Pick<Area, "to" | "label" | "icon">) {
  return (
    <Link
      to={to}
      className="flex h-10 items-center gap-2 rounded-full border border-transparent px-4 text-sm whitespace-nowrap outline-none hover:bg-white/15 focus-visible:ring-3 focus-visible:ring-white/60 focus-visible:ring-inset aria-[current=page]:border-white aria-[current=page]:bg-white/10"
    >
      <Icon aria-hidden className="size-4" />
      {label}
    </Link>
  )
}
