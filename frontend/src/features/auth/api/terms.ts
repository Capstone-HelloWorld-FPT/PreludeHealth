import { queryOptions } from "@tanstack/react-query"

import { apiFetch } from "./client"

export type TermsVersion = {
  version: number
  state: "upcoming" | "in_force" | "past"
  /** Plain text. The first line of a paragraph with several lines is its title. */
  content: string
  /** Null for the first version. */
  changes: string | null
  effective_on: string
  published_at: string
}

export const termsQueries = {
  /** Every version, newest first. It needs no session. */
  all: () =>
    queryOptions({
      queryKey: ["terms"],
      queryFn: async () =>
        (
          await apiFetch<{ versions: Array<TermsVersion> }>(
            "/api/terms",
            {},
            { authenticated: false }
          )
        ).versions,
    }),
  /** The version this person still has to accept, or null. */
  toAccept: () =>
    queryOptions({
      queryKey: ["terms", "to-accept"],
      queryFn: async () =>
        (
          await apiFetch<{ terms: TermsVersion | null }>(
            "/api/terms/acceptance"
          )
        ).terms,
    }),
}

export const acceptTerms = (version: number) =>
  apiFetch<void>("/api/terms/acceptance", {
    method: "PUT",
    body: JSON.stringify({ version }),
  })

export const formatTermsDay = (day: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone: "UTC",
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  }).format(new Date(day))
