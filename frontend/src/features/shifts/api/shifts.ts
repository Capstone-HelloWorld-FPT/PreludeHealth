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
}

export type Staff = Person & {
  is_doctor: boolean
  skills: Array<"physical" | "occupational" | "speech">
  /** Without a completed practising registration nobody gets a new shift. */
  is_registered: boolean
}

export const shiftsQuery = (from: string, to: string) =>
  queryOptions({
    retry,
    queryKey: [...homeKeys.all, "shifts", from, to],
    queryFn: () =>
      apiFetch<{ shifts: Array<Shift>; staff: Array<Staff> }>(
        `/api/shifts?from=${from}&to=${to}`
      ),
    placeholderData: keepPreviousData,
  })
