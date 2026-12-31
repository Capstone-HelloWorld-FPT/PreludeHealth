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

import { shiftsQuery } from "../api/shifts"
import type { Shift, Staff } from "../api/shifts"

export function ShiftsPage() {
  return (
    <WorkPage
      title="Ca làm việc"
      needs={[
        "clinic.shifts.manage",
        "appointments.manage",
        "appointments.covers.assign",
      ]}
    >
      {({ nodes }) => (
        <WeekOfShifts isManager={nodes.includes("clinic.shifts.manage")} />
      )}
    </WorkPage>
  )
}

/** The clinic's working hours. A shift belongs to the half of the day that it starts in. */
const halves = [
  { name: "Sáng", key: "morning", from: "07:30", to: "11:30" },
  { name: "Chiều", key: "afternoon", from: "13:30", to: "17:00" },
]

function WeekOfShifts({ isManager }: { isManager: boolean }) {
  const [chosen, setChosen] = useState<string | null>(null)
  const day = chosen ?? clinicToday()
  const monday = mondayOf(day)
  const days = Array.from({ length: 7 }, (_, i) => addDays(monday, i))
  const { data, isError, error, refetch } = useQuery(
    shiftsQuery(monday, days[6])
  )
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
        onDay={setChosen}
      />
      {isError ? (
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Thử lại
            </Button>
          }
        >
          {errorMessage(error)}
        </GroupNote>
      ) : !data ? (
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
                        shifts={data.shifts.filter(
                          (shift) => shift.staff_id === who.id
                        )}
                        isManager={isManager}
                      />
                    ))}
                  </tbody>
                )
            )}
          </table>
          <p className="mt-3 px-3 text-xs text-muted-foreground">
            Hàng trên: {halves[0].from} – {halves[0].to}. Hàng dưới:{" "}
            {halves[1].from} – {halves[1].to}.
          </p>
        </div>
      )}
    </section>
  )
}

function StaffRow({
  who,
  days,
  shifts,
  isManager,
}: {
  who: Staff
  days: Array<string>
  shifts: Array<Shift>
  isManager: boolean
}) {
  return (
    <tr className="border-b last:border-0">
      <th scope="row" className="px-1 py-2 text-left font-medium sm:px-3">
        <span className="block truncate">{who.full_name}</span>
        {who.skills.length > 0 && (
          <span className="hidden truncate text-xs font-normal text-muted-foreground sm:block">
            {who.skills.map((skill) => skillLabels[skill]).join(", ")}
          </span>
        )}
        {!who.is_registered && (
          <span className="block text-xs font-normal text-destructive">
            Chưa hoàn tất đăng ký hành nghề
          </span>
        )}
      </th>
      {days.map((date) => (
        <td key={date} className="p-0.5 sm:p-1">
          {halves.map((half) => (
            <ShiftCell
              key={half.key}
              label={`${who.full_name}, ${formatDay(date)}, ca ${half.name.toLowerCase()}`}
              staffId={who.id}
              canAdd={who.is_registered}
              from={toInstant(`${date}T${half.from}`)}
              to={toInstant(`${date}T${half.to}`)}
              shift={shifts.find(
                ({ starts_at }) =>
                  dayOf(starts_at) === date &&
                  formatTime(starts_at) < "12" === (half.key === "morning")
              )}
              isManager={isManager}
            />
          ))}
        </td>
      ))}
    </tr>
  )
}

/** Half a day of one person. A click adds their shift, or takes it away again. */
function ShiftCell({
  label,
  staffId,
  canAdd,
  from,
  to,
  shift,
  isManager,
}: {
  label: string
  staffId: number
  canAdd: boolean
  from: string
  to: string
  shift?: Shift
  isManager: boolean
}) {
  const change = useChange()
  const isOver = Date.parse(shift?.ends_at ?? to) < Date.now()
  const hours = shift
    ? `${formatTime(shift.starts_at)} – ${formatTime(shift.ends_at)}`
    : `${formatTime(from)} – ${formatTime(to)}`

  return (
    <button
      type="button"
      aria-label={label}
      aria-pressed={Boolean(shift)}
      title={shift ? `${hours}, ${shift.booked} đã đặt` : hours}
      disabled={!isManager || isOver || change.isPending || (!shift && !canAdd)}
      className={cn(
        "group mt-0.5 flex h-8 w-full items-center justify-center rounded-md text-xs tabular-nums outline-none first:mt-0 focus-visible:ring-3 focus-visible:ring-ring/50 sm:h-7",
        shift
          ? "bg-lagoon/12 font-medium text-lagoon enabled:hover:bg-lagoon/20"
          : "bg-muted/40 enabled:hover:bg-muted",
        isOver && "opacity-50"
      )}
      onClick={() =>
        change.mutate(
          shift
            ? { method: "DELETE", path: `/api/shifts/${shift.id}` }
            : {
                method: "POST",
                path: "/api/shifts",
                body: {
                  client_key: crypto.randomUUID(),
                  staff_id: staffId,
                  starts_at: from,
                  ends_at: to,
                },
              },
          { onError: (error) => toast.error(errorMessage(error)) }
        )
      }
    >
      {shift
        ? shift.booked > 0 && shift.booked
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
