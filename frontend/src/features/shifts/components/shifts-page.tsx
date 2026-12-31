import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"
import { toast } from "sonner"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import {
  DateToolbar,
  GroupNote,
  WorkPage,
  addDays,
  clinicToday,
  dayOf,
  errorMessage,
  formatDateParts,
  formatDay,
  formatShortDay,
  formatTime,
  mondayOf,
  skillLabels,
  toInstant,
  useChange,
} from "@/features/home"
import { cn } from "@/lib/utils"

import { calendarQuery, openHours, shiftsQuery } from "../api/shifts"
import type {
  Availability,
  ClinicCalendar,
  Confirmation,
  Shift,
  Staff,
} from "../api/shifts"
import { OwnShifts } from "./own-shifts"
import { ShiftDialog } from "./shift-dialog"

const seesEverybodyWith = [
  "clinic.shifts.manage",
  "appointments.manage",
  "appointments.covers.assign",
]
const treatsWith = [
  "patients.visits.manage",
  "patients.therapy_sessions.record",
]

export function ShiftsPage() {
  return (
    <WorkPage title="Ca làm việc" needs={[...seesEverybodyWith, ...treatsWith]}>
      {({ nodes }) => {
        const holdsAny = (some: Array<string>) =>
          some.some((node) => nodes.includes(node))
        const seesEverybody = holdsAny(seesEverybodyWith)
        return (
          <>
            {holdsAny(treatsWith) && (
              <OwnShifts seesEverybody={seesEverybody} />
            )}
            {seesEverybody && (
              <WeekOfShifts
                isManager={nodes.includes("clinic.shifts.manage")}
              />
            )}
          </>
        )
      }}
    </WorkPage>
  )
}

/** A shift belongs to the half of the day that it starts in. */
const halves = [
  { name: "Sáng", key: "morning" },
  { name: "Chiều", key: "afternoon" },
] as const

function WeekOfShifts({ isManager }: { isManager: boolean }) {
  const [chosen, setChosen] = useState<string | null>(null)
  const day = chosen ?? clinicToday()
  const monday = mondayOf(day)
  const days = Array.from({ length: 7 }, (_, i) => addDays(monday, i))
  const shifts = useQuery(shiftsQuery(monday, days[6]))
  const calendar = useQuery(calendarQuery(monday, days[6]))
  const data = shifts.data
  const failed = shifts.isError ? shifts : calendar.isError ? calendar : null
  const hoursLabel = (half: (typeof halves)[number]["key"]) => {
    const ranges = days.flatMap((date) => {
      const hours = calendar.data && openHours(calendar.data, date, half)
      return hours ? [`${hours.opens_at} – ${hours.closes_at}`] : []
    })
    return [...new Set(ranges)].join(", ") || "phòng khám nghỉ"
  }
  const drafts =
    (isManager &&
      data?.shifts.filter(
        (it) => !it.is_confirmed && Date.parse(it.ends_at) > Date.now()
      )) ||
    []
  const [refused, setRefused] = useState<Array<string>>([])
  const confirm = useChange<Confirmation>({
    onDone: (answer) => {
      if (answer.confirmed.length > 0) {
        toast.success(`Đã chốt ${answer.confirmed.length} ca.`)
      }
      setRefused(
        answer.refused.map(({ shift_id, message }) => {
          const shift = drafts.find((it) => it.id === shift_id)
          const who = data?.staff.find((it) => it.id === shift?.staff_id)
          return shift && who
            ? `${who.full_name}, ${formatDay(dayOf(shift.starts_at))} ${formatTime(shift.starts_at)}: ${message}`
            : message
        })
      )
    },
  })
  const show = (next: string | null) => {
    setChosen(next)
    setRefused([])
  }
  const groups: Array<[string, Array<Staff>]> = [
    ["Bác sĩ", data?.staff.filter((who) => who.is_doctor) ?? []],
    ["Kỹ thuật viên", data?.staff.filter((who) => !who.is_doctor) ?? []],
  ]

  return (
    <section aria-label="Ca làm việc" className="mt-6">
      <DateToolbar
        title={`${formatShortDay(monday)} – ${formatShortDay(days[6])}`}
        day={day}
        step={7}
        onDay={show}
      />
      {drafts.length > 0 && (
        <GroupNote
          action={
            <Button
              size="sm"
              disabled={confirm.isPending}
              onClick={() =>
                confirm.mutate({
                  method: "PUT",
                  path: "/api/shifts/confirmations",
                  body: { shift_ids: drafts.map((it) => it.id) },
                })
              }
            >
              Chốt {drafts.length} ca nháp
            </Button>
          }
        >
          Ca nháp chưa dùng để đặt lịch.
        </GroupNote>
      )}
      {confirm.isError && (
        <GroupNote isAlert>{errorMessage(confirm.error)}</GroupNote>
      )}
      {refused.map((message) => (
        <GroupNote key={message} isAlert>
          {message}
        </GroupNote>
      ))}
      {failed ? (
        <GroupNote
          isAlert
          action={
            <Button
              variant="outline"
              size="sm"
              onClick={() => void failed.refetch()}
            >
              Thử lại
            </Button>
          }
        >
          {errorMessage(failed.error)}
        </GroupNote>
      ) : !data || !calendar.data ? (
        <Skeleton className="mt-3 h-40 w-full" />
      ) : data.staff.length === 0 ? (
        <EmptyState title="Phòng khám chưa có bác sĩ hoặc kỹ thuật viên nào" />
      ) : (
        <div className="mt-2 overflow-x-auto">
          <table className="w-full table-fixed text-sm">
            <colgroup>
              <col className="w-20 sm:w-52" />
              {days.map((date) => (
                <col key={date} className="min-w-10" />
              ))}
            </colgroup>
            <thead>
              <tr>
                <td />
                {days.map((date) => {
                  const parts = formatDateParts(toInstant(`${date}T12:00`))
                  const isToday = date === clinicToday()
                  return (
                    <th
                      key={date}
                      scope="col"
                      aria-label={formatDay(date)}
                      className={cn(
                        "pb-2 text-xs font-normal text-muted-foreground",
                        isToday && "font-semibold text-lagoon"
                      )}
                    >
                      {parts.weekday}
                      <span className="block text-sm tabular-nums">
                        {Number(date.slice(8))}
                      </span>
                    </th>
                  )
                })}
              </tr>
            </thead>
            {groups.map(
              ([title, members]) =>
                members.length > 0 && (
                  <tbody key={title}>
                    <tr>
                      <th
                        scope="rowgroup"
                        colSpan={8}
                        className="h-9 rounded-lg bg-muted/70 px-3 text-left font-medium"
                      >
                        {title}{" "}
                        <span className="font-normal text-muted-foreground">
                          {members.length}
                        </span>
                      </th>
                    </tr>
                    {members.map((who) => (
                      <StaffRow
                        key={who.id}
                        who={who}
                        days={days}
                        calendar={calendar.data}
                        shifts={data.shifts.filter(
                          (shift) => shift.staff_id === who.id
                        )}
                        availabilities={data.availabilities.filter(
                          (it) => it.staff_id === who.id
                        )}
                        isManager={isManager}
                      />
                    ))}
                  </tbody>
                )
            )}
          </table>
          <p className="mt-3 px-3 text-xs text-muted-foreground">
            Hàng trên: {hoursLabel("morning")}. Hàng dưới:{" "}
            {hoursLabel("afternoon")}. Số trong ô là số lịch đã đặt.
          </p>
        </div>
      )}
    </section>
  )
}

function StaffRow({
  who,
  days,
  calendar,
  shifts,
  availabilities,
  isManager,
}: {
  who: Staff
  days: Array<string>
  calendar: ClinicCalendar
  shifts: Array<Shift>
  availabilities: Array<Availability>
  isManager: boolean
}) {
  const [opened, setOpened] = useState<{
    date: string
    open: ReturnType<typeof openHours>
    shift?: Shift
  } | null>(null)
  return (
    <tr className="border-b last:border-0">
      <th scope="row" className="px-1 py-2 text-left font-medium sm:px-3">
        <span className="block truncate">{who.full_name}</span>
        {who.skills.length > 0 && (
          <span className="hidden truncate text-xs font-normal text-muted-foreground sm:block">
            {who.skills.map((skill) => skillLabels[skill]).join(", ")}
          </span>
        )}
        {who.is_collaborator && (
          <span className="block text-xs font-normal text-muted-foreground">
            Cộng tác
          </span>
        )}
        {!who.is_registered && (
          <span className="block text-xs font-normal text-destructive">
            Chưa hoàn tất đăng ký hành nghề
          </span>
        )}
        {opened && (
          <ShiftDialog
            who={who}
            date={opened.date}
            open={
              opened.open && {
                from: opened.open.opens_at,
                to: opened.open.closes_at,
              }
            }
            shift={opened.shift}
            availabilities={availabilities}
            onClose={() => setOpened(null)}
          />
        )}
      </th>
      {days.map((date) => (
        <td key={date} className="p-0.5 sm:p-1">
          {halves.map((half) => {
            const open = openHours(calendar, date, half.key)
            const theirs = shifts.filter(
              ({ starts_at }) =>
                dayOf(starts_at) === date &&
                formatTime(starts_at) < "12" === (half.key === "morning")
            )
            return (theirs.length > 0 ? theirs : [undefined]).map((shift) => (
              <ShiftCell
                key={half.key + (shift?.id ?? "")}
                label={`${who.full_name}, ${formatDay(date)}, ca ${half.name.toLowerCase()}`}
                canAdd={who.is_registered}
                date={date}
                open={open}
                shift={shift}
                isManager={isManager}
                onOpen={() => setOpened({ date, open, shift })}
              />
            ))
          })}
        </td>
      ))}
    </tr>
  )
}

/** One shift, or the place for one, of one person in half a day. A click opens it. */
function ShiftCell({
  label,
  canAdd: isRegistered,
  date,
  open,
  shift,
  isManager,
  onOpen,
}: {
  label: string
  canAdd: boolean
  date: string
  /** Null when the clinic is closed. */
  open: { opens_at: string; closes_at: string } | null
  shift?: Shift
  isManager: boolean
  onOpen: () => void
}) {
  const canAdd = isRegistered && open !== null
  const endsAt =
    shift?.ends_at ?? toInstant(`${date}T${open?.closes_at ?? "23:59"}`)
  const isOver = Date.parse(endsAt) < Date.now()
  const hours = shift
    ? `${formatTime(shift.starts_at)} – ${formatTime(shift.ends_at)}`
    : open
      ? `${open.opens_at} – ${open.closes_at}`
      : "Phòng khám nghỉ"
  const state = shift
    ? shift.is_confirmed
      ? `, ${hours}, ${shift.booked} đã đặt`
      : `, ${hours}, ca nháp`
    : open
      ? ", chưa có ca"
      : ", phòng khám nghỉ"

  return (
    <button
      type="button"
      aria-label={label + state}
      title={hours + (shift ? state.slice(hours.length + 2) : "")}
      disabled={!isManager || isOver || (!shift && !canAdd)}
      className={cn(
        "group mt-0.5 flex h-8 w-full items-center justify-center rounded-md text-xs tabular-nums outline-none first:mt-0 focus-visible:ring-3 focus-visible:ring-ring/50 sm:h-7",
        shift
          ? shift.is_confirmed
            ? "bg-lagoon/12 font-medium text-lagoon enabled:hover:bg-lagoon/20"
            : "border border-dashed border-lagoon text-lagoon enabled:hover:bg-lagoon/10"
          : open
            ? "bg-muted/40 enabled:hover:bg-muted"
            : "border border-dashed",
        isOver && "opacity-50"
      )}
      onClick={onOpen}
    >
      {shift
        ? shift.is_confirmed
          ? shift.booked > 0 && shift.booked
          : "Nháp"
        : !isOver &&
          isManager &&
          canAdd && (
            <PlusIcon
              aria-hidden
              className="size-3.5 text-muted-foreground opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"
            />
          )}
    </button>
  )
}
