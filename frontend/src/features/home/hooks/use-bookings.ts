import { useQuery } from "@tanstack/react-query"

import { homeQueries } from "../api/home"

export type BookingSources = { seesVisits: boolean; seesSessions: boolean }

/** The visits and therapy sessions of some days, earliest first. */
export function useBookings(
  from: string,
  to: string,
  { seesVisits, seesSessions }: BookingSources
) {
  const visits = useQuery({
    ...homeQueries.visits(from, to),
    enabled: seesVisits,
  })
  const sessions = useQuery({
    ...homeQueries.sessions(from, to),
    enabled: seesSessions,
  })
  const failed = [visits, sessions].filter((query) => query.isError)

  return {
    entries: [...(visits.data ?? []), ...(sessions.data ?? [])].sort(
      (a, b) => Date.parse(a.starts_at) - Date.parse(b.starts_at)
    ),
    isLoading: visits.isLoading || sessions.isLoading,
    isError: failed.length > 0,
    retry: () => failed.forEach((query) => void query.refetch()),
  }
}
