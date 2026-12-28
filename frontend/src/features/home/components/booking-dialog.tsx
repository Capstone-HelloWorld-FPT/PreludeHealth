import {
  CircleDotIcon,
  ClockIcon,
  DumbbellIcon,
  MessageCircleQuestionIcon,
  StethoscopeIcon,
  UserRoundIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"
import type { ReactNode } from "react"

import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

import { isTherapy, useCheckIn, useMarkMissed } from "../api/home"
import {
  ageOf,
  dayOf,
  formatBirthDate,
  formatDay,
  formatTime,
} from "../clinic-time"
import { kindLabels, statusLabels } from "../labels"
import type { DayEntry } from "../types"
import { FormError } from "./tasks/parts"

/** What a line of the list leaves out. */
export function BookingDialog({
  entry,
  canCheckIn,
  canMarkMissed,
  canExamine,
  canOpenSession,
  onClose,
}: {
  entry: DayEntry
  canCheckIn: boolean
  canMarkMissed: boolean
  canExamine: boolean
  canOpenSession: boolean
  onClose: () => void
}) {
  const checkIn = useCheckIn()
  const markMissed = useMarkMissed()
  const isPending = checkIn.isPending || markMissed.isPending
  const { patient, staff, starts_at, ends_at } = entry

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{patient.full_name}</DialogTitle>
          <DialogDescription>
            {patient.date_of_birth
              ? `${ageOf(patient.date_of_birth)} years · ${formatBirthDate(patient.date_of_birth)}`
              : "No birth date"}
          </DialogDescription>
        </DialogHeader>
        <ul className="space-y-2.5">
          <Line icon={ClockIcon}>
            {formatDay(dayOf(starts_at))}, {formatTime(starts_at)}
            {ends_at && ` – ${formatTime(ends_at)}`}
          </Line>
          <Line icon={isTherapy(entry) ? DumbbellIcon : StethoscopeIcon}>
            {kindLabels[entry.kind]}
          </Line>
          <Line icon={UserRoundIcon}>
            {staff.full_name}
            {entry.isCovering && " (covering)"}
          </Line>
          <Line icon={CircleDotIcon}>{statusLabels[entry.status]}</Line>
          {entry.isUnanswered && (
            <Line icon={MessageCircleQuestionIcon}>
              Hasn&apos;t said if they keep the day
            </Line>
          )}
        </ul>
        <FormError error={checkIn.error ?? markMissed.error} />
        {canExamine && (
          <DialogFooter>
            <Button
              nativeButton={false}
              render={
                <Link
                  to="/patients/$patientId"
                  params={{ patientId: patient.id }}
                  search={{ examine: true }}
                />
              }
            >
              Examine
            </Button>
          </DialogFooter>
        )}
        {canOpenSession && (
          <DialogFooter>
            <Button
              nativeButton={false}
              render={
                <Link
                  to="/sessions/$sessionId"
                  params={{ sessionId: entry.id }}
                />
              }
            >
              Open session
            </Button>
          </DialogFooter>
        )}
        {(canCheckIn || canMarkMissed) && (
          <DialogFooter>
            {canMarkMissed && (
              <Button
                variant="outline"
                disabled={isPending}
                onClick={() => markMissed.mutate(entry, { onSuccess: onClose })}
              >
                Didn&apos;t come
              </Button>
            )}
            {canCheckIn && (
              <Button
                disabled={isPending}
                onClick={() => checkIn.mutate(entry, { onSuccess: onClose })}
              >
                Check in
              </Button>
            )}
          </DialogFooter>
        )}
      </DialogContent>
    </Dialog>
  )
}

function Line({
  icon: Icon,
  children,
}: {
  icon: LucideIcon
  children: ReactNode
}) {
  return (
    <li className="flex items-center gap-3">
      <Icon aria-hidden className="size-4 shrink-0 text-muted-foreground" />
      <span>{children}</span>
    </li>
  )
}
