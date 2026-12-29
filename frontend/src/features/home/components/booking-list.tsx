import { useId, useState } from "react"
import {
  CalendarIcon,
  CheckIcon,
  ChevronDownIcon,
  CircleAlertIcon,
  CircleCheckIcon,
  CircleDotIcon,
  CircleIcon,
  CircleXIcon,
  MessageCircleQuestionIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"
import { toast } from "sonner"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

import { errorMessage, isTherapy, useCheckIn } from "../api/home"
import {
  addDays,
  clinicToday,
  dayOf,
  formatDay,
  formatShortDay,
  formatTime,
  mondayOf,
} from "../clinic-time"
import { useBookings } from "../hooks/use-bookings"
import type { BookingSources } from "../hooks/use-bookings"
import { kindLabels, statusLabels } from "../labels"
import type { DayEntry, DayStatus } from "../types"
import { BookingDialog } from "./booking-dialog"
import { DateToolbar } from "./date-toolbar"
import { GroupNote } from "./group"

type BookingGroup = {
  key: string
  title: string
  status?: DayStatus
  /** The days of this week that are over don't push today down. */
  isPast?: boolean
  entries: Array<DayEntry>
}

/**
 * Bookings as a list, one line each. Whoever works with everybody's bookings
 * sees one day by status; others see their own week by day.
 */
export function BookingList({
  seesEverybody,
  checksIn,
  examinerId,
  therapistId,
  ...sources
}: BookingSources & {
  seesEverybody: boolean
  checksIn: boolean
  /** Whose patients can be examined from here. */
  examinerId?: number
  /** Whose therapy sessions can be opened from here. */
  therapistId?: number
}) {
  const today = clinicToday()
  // Without a chosen day, the list moves on at midnight.
  const [chosen, setChosen] = useState<string | null>(null)
  const [openId, setOpenId] = useState<string | null>(null)
  const day = chosen ?? today

  const from = seesEverybody ? day : mondayOf(day)
  const to = seesEverybody ? day : addDays(from, 6)
  const { entries, isLoading, isError, retry } = useBookings(from, to, sources)
  const groups = seesEverybody ? byStatus(entries) : byDay(entries, today)
  const opened = entries.find((entry) => entry.id === openId)

  const canCheckIn = (entry: DayEntry) =>
    checksIn && entry.status === "booked" && dayOf(entry.starts_at) === today

  return (
    <section aria-label="Lịch hẹn" className="mt-8" aria-busy={isLoading}>
      <DateToolbar
        title={
          seesEverybody
            ? formatDay(day)
            : `${formatShortDay(from)} – ${formatShortDay(to)}`
        }
        day={day}
        step={seesEverybody ? 1 : 7}
        onDay={setChosen}
      />
      {isError && (
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={retry}>
              Thử lại
            </Button>
          }
        >
          Không tải được toàn bộ lịch hẹn.
        </GroupNote>
      )}
      {isLoading ? (
        <div className="mt-3 space-y-2" aria-hidden>
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
        </div>
      ) : (
        !isError &&
        entries.length === 0 && (
          <EmptyState icon={CalendarIcon} title="Chưa có lịch hẹn" />
        )
      )}
      {groups.map((group) => (
        <BookingGroupList
          key={group.key}
          group={group}
          showsStaff={seesEverybody}
          canCheckIn={canCheckIn}
          onOpen={setOpenId}
        />
      ))}
      {opened && (
        <BookingDialog
          entry={opened}
          canCheckIn={canCheckIn(opened)}
          canMarkMissed={
            checksIn &&
            opened.status === "booked" &&
            Date.parse(opened.ends_at ?? opened.starts_at) <= Date.now()
          }
          canExamine={
            opened.status === "checked_in" &&
            opened.staff.id === examinerId &&
            !isTherapy(opened)
          }
          canOpenSession={isTherapy(opened) && opened.staff.id === therapistId}
          onClose={() => setOpenId(null)}
        />
      )}
    </section>
  )
}

/** Who is here comes first, and what is over comes last. */
const statusOrder: Array<DayStatus> = [
  "checked_in",
  "booked",
  "missed",
  "not_done",
  "completed",
  "cancelled",
]

function byStatus(entries: Array<DayEntry>): Array<BookingGroup> {
  return statusOrder
    .map((status) => ({
      key: status,
      title: statusLabels[status],
      status,
      entries: entries.filter((entry) => entry.status === status),
    }))
    .filter((group) => group.entries.length > 0)
}

function byDay(entries: Array<DayEntry>, today: string): Array<BookingGroup> {
  const days = [...new Set(entries.map(({ starts_at }) => dayOf(starts_at)))]
  return days.map((day) => ({
    key: day,
    title: day === today ? "Hôm nay" : formatDay(day),
    isPast: day < today && mondayOf(day) === mondayOf(today),
    entries: entries.filter(({ starts_at }) => dayOf(starts_at) === day),
  }))
}

function BookingGroupList({
  group: { title, status, isPast = false, entries },
  showsStaff,
  canCheckIn,
  onOpen,
}: {
  group: BookingGroup
  showsStaff: boolean
  canCheckIn: (entry: DayEntry) => boolean
  onOpen: (id: string) => void
}) {
  const id = useId()
  const [isOpen, setIsOpen] = useState(!isPast)

  return (
    <div className="mt-2">
      <h3>
        <button
          type="button"
          aria-expanded={isOpen}
          aria-controls={id}
          className="flex h-9 w-full items-center gap-2 rounded-lg bg-muted/70 px-3 text-sm outline-none hover:bg-muted focus-visible:ring-3 focus-visible:ring-ring/50"
          onClick={() => setIsOpen(!isOpen)}
        >
          {status && <StatusIcon status={status} />}
          <span className="font-medium">{title}</span>{" "}
          <span className="text-muted-foreground tabular-nums">
            {entries.length}
          </span>
          <ChevronDownIcon
            aria-hidden
            className={cn(
              "ml-auto size-4 text-muted-foreground transition-transform",
              !isOpen && "-rotate-90"
            )}
          />
        </button>
      </h3>
      <ul id={id} hidden={!isOpen}>
        {entries.map((entry) => (
          <BookingRow
            key={entry.id}
            entry={entry}
            showsStaff={showsStaff}
            canCheckIn={canCheckIn(entry)}
            onOpen={() => onOpen(entry.id)}
          />
        ))}
      </ul>
    </div>
  )
}

function BookingRow({
  entry,
  showsStaff,
  canCheckIn,
  onOpen,
}: {
  entry: DayEntry
  showsStaff: boolean
  canCheckIn: boolean
  onOpen: () => void
}) {
  const checkIn = useCheckIn()
  const { patient, staff, starts_at, kind, status, isUnanswered } = entry
  const isOff = status === "cancelled"

  return (
    <li className="flex items-center rounded-lg pr-1.5 hover:bg-muted/50">
      <button
        type="button"
        aria-label={`${patient.full_name}, ${formatTime(starts_at)}, ${kindLabels[kind]}, ${statusLabels[status]}`}
        className="flex h-12 min-w-0 flex-1 items-center gap-3 rounded-lg px-3 text-left text-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50 sm:h-9"
        onClick={onOpen}
      >
        <span className="w-10 shrink-0 text-muted-foreground tabular-nums">
          {formatTime(starts_at)}
        </span>
        <StatusIcon status={status} />
        <span className="min-w-0 flex-1">
          <span
            className={cn(
              "block truncate font-medium",
              isOff && "font-normal text-muted-foreground"
            )}
          >
            {patient.full_name}
          </span>
          {showsStaff && (
            <span className="block truncate text-xs text-muted-foreground sm:hidden">
              {staff.full_name}
            </span>
          )}
        </span>
        {isUnanswered && (
          <MessageCircleQuestionIcon
            aria-hidden
            className="size-4 shrink-0 text-muted-foreground"
          />
        )}
        <span className="hidden shrink-0 text-muted-foreground sm:block">
          {kindLabels[kind]}
        </span>
        {showsStaff && (
          <span className="hidden w-44 shrink-0 truncate text-right text-muted-foreground sm:block">
            {staff.full_name}
          </span>
        )}
      </button>
      {/* Keeps the names of the staff in line. */}
      {showsStaff && (
        <span className="flex w-9 shrink-0 justify-end">
          {canCheckIn && (
            <Button
              variant="outline"
              size="icon-sm"
              aria-label={`Tiếp nhận ${patient.full_name}`}
              title="Tiếp nhận"
              disabled={checkIn.isPending}
              onClick={() =>
                checkIn.mutate(entry, {
                  onError: (error) => toast.error(errorMessage(error)),
                })
              }
            >
              <CheckIcon aria-hidden />
            </Button>
          )}
        </span>
      )}
    </li>
  )
}

const statusIcons: Record<DayStatus, [LucideIcon, string]> = {
  booked: [CircleIcon, "text-muted-foreground"],
  checked_in: [CircleDotIcon, "text-lagoon"],
  completed: [CircleCheckIcon, "text-cite"],
  missed: [CircleAlertIcon, "text-destructive"],
  not_done: [CircleAlertIcon, "text-destructive"],
  cancelled: [CircleXIcon, "text-muted-foreground"],
}

function StatusIcon({ status }: { status: DayStatus }) {
  const [Icon, color] = statusIcons[status]
  return <Icon aria-hidden className={cn("size-4 shrink-0", color)} />
}
