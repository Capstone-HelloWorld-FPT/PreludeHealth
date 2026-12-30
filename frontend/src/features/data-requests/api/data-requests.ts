import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { DataRequest, DataRequestKind } from "@/features/home"

export type AskablePatient = {
  patient: { id: string; full_name: string }
  requester_kind: "patient" | "representative"
  main_doctor?: string | null
}

export type Deadlines = {
  acknowledge_working_days: number
  allowances: Array<{
    kind: DataRequestKind
    answer_days: number
    answer_days_with_outside_party: number
    extension_days: number
  }>
}

export type AskOptions = Deadlines & { patients: Array<AskablePatient> }

type DataRequestPage = {
  data_requests: Array<DataRequest>
  next_cursor: string | null
}

const keys = [...homeKeys.all, "data-requests"]

const pages = (path: string, params: Record<string, string> = {}) =>
  infiniteQueryOptions({
    retry,
    queryKey: [...keys, path, params],
    queryFn: ({ pageParam }) => {
      const query = new URLSearchParams({ ...params, limit: "50" })
      if (pageParam) query.set("cursor", pageParam)
      return apiFetch<DataRequestPage>(`${path}?${query}`)
    },
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor,
  })

export const dataRequestQueries = {
  mine: () => pages("/api/me/data-requests"),
  followed: (isOverdueOnly: boolean): ReturnType<typeof pages> =>
    pages(
      "/api/data-requests",
      isOverdueOnly ? { is_overdue: "true" } : undefined
    ),
  options: () =>
    queryOptions({
      retry,
      queryKey: [...keys, "options"],
      queryFn: () => apiFetch<AskOptions>("/api/me/data-requests/options"),
    }),
  loggedDetail: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...keys, id],
      queryFn: async () =>
        (
          await apiFetch<{ data_request: DataRequest }>(
            `/api/data-requests/${id}`
          )
        ).data_request,
      staleTime: Infinity,
      gcTime: 0,
    }),
}
