import { infiniteQueryOptions, queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { Complaint } from "@/features/home"

export type Calendar = "none" | "sample" | "clinic"

type ComplaintPage = {
  complaints: Array<Complaint>
  next_cursor: string | null
  calendar: Calendar
  answer_working_days: number | null
  known_phone?: string | null
}

const keys = [...homeKeys.all, "complaints"]

const pages = (path: string, params: Record<string, string> = {}) =>
  infiniteQueryOptions({
    retry,
    queryKey: [...keys, path, params],
    queryFn: ({ pageParam }) => {
      const query = new URLSearchParams({ ...params, limit: "50" })
      if (pageParam) query.set("cursor", pageParam)
      return apiFetch<ComplaintPage>(`${path}?${query}`)
    },
    initialPageParam: "",
    getNextPageParam: (page) => page.next_cursor,
  })

export const complaintQueries = {
  mine: () => pages("/api/me/complaints"),
  followed: (isOverdueOnly: boolean): ReturnType<typeof pages> =>
    pages("/api/complaints", isOverdueOnly ? { is_overdue: "true" } : {}),
  detail: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...keys, id],
      queryFn: async () =>
        (await apiFetch<{ complaint: Complaint }>(`/api/complaints/${id}`))
          .complaint,
      staleTime: Infinity,
      gcTime: 0,
    }),
}
