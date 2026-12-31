import { keepPreviousData, queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { Person } from "@/features/home"

export type Shift = {
  id: string
  staff_id: number
  starts_at: string
  ends_at: string
  /** How many bookings it has. */
  booked: number
  /** A draft is never used to choose somebody or to book. */
  is_confirmed: boolean
  /** Whether a collaborator said that they don't work elsewhere then. */
  has_no_conflict: boolean
}

/** When a collaborator can work. */
export type Availability = {
  id: string
  staff_id: number
  starts_at: string
  ends_at: string
}

export type Confirmation = {
  confirmed: Array<string>
  refused: Array<{ shift_id: string; message: string }>
}

export type Staff = Person & {
  is_doctor: boolean
  skills: Array<"physical" | "occupational" | "speech">
  /** Without a completed practising registration nobody gets a new shift. */
  is_registered: boolean
  /** Their shifts need their free time and their own confirmation. */
  is_collaborator: boolean
  /** When they are registered to practise at the clinic, from 1 for Monday. */
  hours: Array<{ weekday: number; starts_at: string; ends_at: string }>
}

export const shiftsQuery = (from: string, to: string) =>
  queryOptions({
    retry,
    queryKey: [...homeKeys.all, "shifts", from, to],
    queryFn: () =>
      apiFetch<{
        shifts: Array<Shift>
        staff: Array<Staff>
        /** Empty for whoever doesn't manage the shifts. */
        availabilities: Array<Availability>
      }>(`/api/shifts?from=${from}&to=${to}`),
    placeholderData: keepPreviousData,
  })

export const ownShiftsQuery = (from: string, to: string) =>
  queryOptions({
    retry,
    queryKey: [...homeKeys.all, "own-shifts", from, to],
    queryFn: () =>
      apiFetch<{
        is_collaborator: boolean
        shifts: Array<Shift>
        availabilities: Array<Availability>
      }>(`/api/me/shifts?from=${from}&to=${to}`),
  })

export type Half = "morning" | "afternoon"

export type OpeningHours = {
  /** 0 is Sunday. */
  weekday: number
  half: Half
  opens_at: string
  closes_at: string
}

export type ClinicClosure = {
  id: string
  day: string
  half: "whole" | Half
  /** Legal deadlines skip only the holidays by law. */
  kind: "legal" | "clinic"
  name: string
}

export type ClinicCalendar = {
  /** A half that isn't listed is closed every week. Empty until the clinic enters them. */
  opening_hours: Array<OpeningHours>
  closures: Array<ClinicClosure>
}

export const calendarQuery = (from: string, to: string) =>
  queryOptions({
    retry,
    queryKey: [...homeKeys.all, "clinic-calendar", from, to],
    queryFn: () =>
      apiFetch<ClinicCalendar>(`/api/clinic-calendar?from=${from}&to=${to}`),
    placeholderData: keepPreviousData,
  })

const usualHours = {
  morning: { opens_at: "07:30", closes_at: "11:30" },
  afternoon: { opens_at: "13:30", closes_at: "17:00" },
}

/** When the clinic is open in one half of a day, or null when it is closed. */
export function openHours(calendar: ClinicCalendar, day: string, half: Half) {
  const isClosed = calendar.closures.some(
    (it) => it.day === day && (it.half === "whole" || it.half === half)
  )
  if (isClosed) return null
  if (calendar.opening_hours.length === 0) return usualHours[half]
  const weekday = new Date(day).getUTCDay()
  return (
    calendar.opening_hours.find(
      (it) => it.weekday === weekday && it.half === half
    ) ?? null
  )
}
