import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { ApiError } from "@/features/auth"
import { cn } from "@/lib/utils"

import { homeQueries, useChange } from "../api/home"
import { formatDateParts, formatTime } from "../clinic-time"
import { useNow } from "../hooks/use-now"
import { statusLabels } from "../labels"
import type { Appointment, DayStatus } from "../types"
import { AnotherDayDialog, CancelDialog } from "./appointment-dialogs"
import { AskBar } from "./ask-bar"
import { Group, GroupNote } from "./group"
import { HomeExercises } from "./home-exercises"
import { FormError } from "./tasks/parts"

const kindLabels: Record<Appointment["kind"], string> = {
  visit: "Visit",
  therapy_session: "Therapy session",
}

/** The patient's own bookings, for an account without any staff permission. */
export function PatientHome({ asks }: { asks: boolean }) {
  const { data, error, isPending, refetch } = useQuery(
    homeQueries.appointments()
  )
  const now = useNow()
  // Not linked to a patient's record.
  const isNobody = error instanceof ApiError && error.status === 404

  if (isPending) return <Skeleton className="mt-8 h-9 w-full" />

  if (isNobody) {
    return asks ? (
      <AskBar />
    ) : (
      <div className="mt-8">
        <GroupNote>
          There is nothing here for your account yet. The clinic can give you
          access.
        </GroupNote>
      </div>
    )
  }

  const isAhead = (it: Appointment) =>
    (it.status === "booked" && Date.parse(it.starts_at) > now) ||
    it.status === "checked_in"
  const coming = data?.filter(isAhead) ?? []
  const rest = data?.filter((it) => !isAhead(it)) ?? []

  return (
    <>
      {asks && <AskBar />}
      <HomeExercises />
      <Group title="Coming up" count={error ? undefined : coming.length}>
        {error ? (
          <GroupNote
            isAlert
            action={
              <Button
                variant="outline"
                size="sm"
                onClick={() => void refetch()}
              >
                Try again
              </Button>
            }
          >
            {error instanceof ApiError && error.status === 403
              ? "The clinic hasn't opened your bookings here yet. Please phone them."
              : "Your bookings can't be shown right now. Please phone the clinic about them."}
          </GroupNote>
        ) : coming.length > 0 ? (
          <ul>
            {coming.map((it, index) => (
              <AppointmentRow
                key={it.id}
                appointment={it}
                isNext={index === 0}
              />
            ))}
          </ul>
        ) : (
          <GroupNote>
            You have no bookings ahead. Phone the clinic to make one.
          </GroupNote>
        )}
      </Group>
      {rest.length > 0 && (
        <Group title="Other bookings" count={rest.length}>
          <ul>
            {rest.map((it) => (
              <AppointmentRow key={it.id} appointment={it} />
            ))}
          </ul>
        </Group>
      )}
    </>
  )
}

/** The day on the left, and what happens on it beside a bar. */
function AppointmentRow({
  appointment,
  isNext = false,
}: {
  appointment: Appointment
  isNext?: boolean
}) {
  const [dialog, setDialog] = useState<"cancel" | "another_day" | null>(null)
  const choose = useChange({ success: "Thank you. The clinic knows." })
  const { status } = appointment
  const { weekday, date } = formatDateParts(appointment.starts_at)
  const answer = (choice: "keep_day" | "reschedule") =>
    choose.mutate({
      method: "PUT",
      path: `/api/visits/${appointment.id}/patient-choice`,
      body: { choice },
    })

  return (
    <li className="flex gap-4 px-3 py-4 text-sm">
      <p className="w-14 shrink-0">
        <span className="block text-muted-foreground">{weekday}</span>
        <span className="block font-medium">{date}</span>
      </p>
      <div
        className={cn(
          "min-w-0 flex-1 space-y-3 border-l-2 pl-4",
          isNext && "border-cite"
        )}
      >
        <div>
          <p className="font-medium">
            {kindLabels[appointment.kind]} with {appointment.staff.full_name}
          </p>
          <p className="text-muted-foreground">
            <time dateTime={appointment.starts_at}>
              {formatTime(appointment.starts_at)}
            </time>
            {status !== "booked" &&
              ` · ${status === "recorded" ? "Completed" : statusLabels[status as DayStatus]}`}
            {status === "booked" &&
              !appointment.may_change &&
              !appointment.may_choose &&
              " · To change it, please phone the clinic."}
          </p>
        </div>
        {appointment.may_choose && (
          <p>
            Your usual doctor is away, so {appointment.staff.full_name} would
            see you. Do you keep this day?
          </p>
        )}
        {(appointment.may_choose || appointment.may_change) && (
          <div className="flex flex-wrap gap-2">
            {appointment.may_choose ? (
              <>
                <Button
                  disabled={choose.isPending}
                  onClick={() => answer("keep_day")}
                >
                  Keep this day
                </Button>
                <Button
                  variant="outline"
                  disabled={choose.isPending}
                  onClick={() => answer("reschedule")}
                >
                  I want another day
                </Button>
              </>
            ) : (
              <Button
                variant="outline"
                onClick={() => setDialog("another_day")}
              >
                Ask for another day
              </Button>
            )}
            {appointment.may_change && (
              <Button variant="ghost" onClick={() => setDialog("cancel")}>
                Cancel it
              </Button>
            )}
          </div>
        )}
        <FormError error={choose.error} />
        {dialog === "cancel" && (
          <CancelDialog
            appointment={appointment}
            onClose={() => setDialog(null)}
          />
        )}
        {dialog === "another_day" && (
          <AnotherDayDialog
            appointment={appointment}
            onClose={() => setDialog(null)}
          />
        )}
      </div>
    </li>
  )
}
