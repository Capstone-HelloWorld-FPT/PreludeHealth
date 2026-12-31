import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query"
import { toast } from "sonner"

import { ApiError, apiError, apiFetch, authFetch } from "@/features/auth"

import type {
  Access,
  Appointment,
  AssignedOrder,
  CallTask,
  ClinicProfile,
  Closure,
  Complaint,
  DataBreach,
  DataRequest,
  DayEntry,
  DoctorChange,
  DoctorChangeDetail,
  MyExercises,
  Notification,
  Proposal,
  RoadmapVersionDetail,
  TherapistCandidate,
  TherapyOrder,
  TherapyOrders,
  TherapySession,
  UnwellAlert,
  Visit,
  WaitingClinicConsent,
  WaitingDecisions,
} from "../types"

const MINUTE = 60 * 1000

/** Everything about the clinic's day is under `all`, so one change brings every page up to date. */
export const homeKeys = {
  all: ["home"] as const,
  access: ["home", "access"] as const,
  notifications: ["home", "notifications"] as const,
}

/** A refusal stays a refusal, and the API logs each one. Only an unreachable server is worth another try. */
export const retry = (failures: number, error: Error) =>
  failures < 2 && !(error instanceof ApiError)

const live = { retry, refetchInterval: MINUTE }

export const homeQueries = {
  access: () =>
    queryOptions({
      queryKey: homeKeys.access,
      queryFn: async (): Promise<Access> => {
        const { permissions } = await apiFetch<{
          permissions: Array<{
            node: string
            allowed: boolean
            source: { type: string } | null
          }>
        }>("/api/me/roles")
        return {
          nodes: permissions.filter((p) => p.allowed).map((p) => p.node),
          isSuperAdmin: permissions.some(
            (p) => p.source?.type === "super_admin"
          ),
        }
      },
    }),
  /** Null until the clinic filled it in. */
  clinic: () =>
    queryOptions({
      retry,
      queryKey: ["home", "clinic"],
      queryFn: async () =>
        (await apiFetch<{ clinic: ClinicProfile | null }>("/api/clinic"))
          .clinic,
    }),
  notifications: () =>
    queryOptions({
      ...live,
      queryKey: homeKeys.notifications,
      queryFn: () =>
        apiFetch<{ notifications: Array<Notification>; unread_count: number }>(
          "/api/me/notifications"
        ),
    }),
  visits: (from: string, to: string) =>
    queryOptions({
      ...live,
      queryKey: ["home", "visits", from, to],
      queryFn: async () =>
        (
          await fetchAll<"visits", Visit>("visits", "/api/visits", { from, to })
        ).flatMap(visitEntry),
    }),
  sessions: (from: string, to: string) =>
    queryOptions({
      ...live,
      queryKey: ["home", "sessions", from, to],
      queryFn: async () =>
        (
          await fetchAll<"sessions", TherapySession>(
            "sessions",
            "/api/therapy-sessions",
            { from, to }
          )
        ).map(sessionEntry),
    }),
  alerts: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "alerts"],
      queryFn: async () =>
        (await apiFetch<{ alerts: Array<UnwellAlert> }>("/api/alerts")).alerts,
    }),
  myExercises: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "my-exercises"],
      queryFn: () => apiFetch<MyExercises>("/api/me/exercises"),
    }),
  calls: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "calls"],
      queryFn: () =>
        fetchAll<"call_tasks", CallTask>("call_tasks", "/api/call-tasks"),
    }),
  orders: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "orders"],
      queryFn: async (): Promise<TherapyOrders> => {
        const pages = await fetchPages<
          TherapyOrders & { next_cursor: string | null }
        >("/api/therapy-orders", { status: "waiting" })
        return {
          assigned_by: pages[0].assigned_by,
          orders: pages.flatMap((page): Array<TherapyOrder> => page.orders),
        }
      },
    }),
  /** The orders a therapist took, or everybody's for whoever assigns them. */
  assignedOrders: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "orders", "assigned"],
      queryFn: () =>
        fetchAll<"orders", AssignedOrder>("orders", "/api/therapy-orders", {
          status: "assigned",
        }),
    }),
  candidates: (orderId: string) =>
    queryOptions({
      retry,
      queryKey: ["home", "orders", orderId, "candidates"],
      queryFn: async () =>
        (
          await apiFetch<{ candidates: Array<TherapistCandidate> }>(
            `/api/therapy-orders/${orderId}/therapist-candidates`
          )
        ).candidates,
    }),
  closures: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "closures"],
      queryFn: async () =>
        (await apiFetch<{ closures: Array<Closure> }>("/api/episode-closures"))
          .closures,
    }),
  proposals: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "proposals"],
      queryFn: () =>
        fetchAll<"proposals", Proposal>("proposals", "/api/proposals", {
          status: "pending",
        }),
    }),
  doctorChanges: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "doctor-changes"],
      queryFn: () =>
        fetchAll<"requests", DoctorChange>(
          "requests",
          "/api/assignment-requests",
          { status: "pending" }
        ),
    }),
  doctorChange: (id: string) =>
    queryOptions({
      retry,
      queryKey: ["home", "doctor-changes", id],
      queryFn: () =>
        apiFetch<DoctorChangeDetail>(`/api/assignment-requests/${id}`),
    }),
  waitingDecisions: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "waiting-decisions"],
      queryFn: () => apiFetch<WaitingDecisions>("/api/me/waiting-decisions"),
    }),
  waitingClinicConsents: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "waiting-clinic-consents"],
      queryFn: async () =>
        (
          await apiFetch<{
            waiting_clinic_consents: Array<WaitingClinicConsent>
          }>("/api/waiting-clinic-consents")
        ).waiting_clinic_consents,
    }),
  roadmapVersion: (id: string) =>
    queryOptions({
      retry,
      queryKey: ["home", "roadmap-versions", id],
      queryFn: () =>
        apiFetch<RoadmapVersionDetail>(`/api/roadmap-versions/${id}`),
    }),
  openComplaints: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "complaints", "open"],
      queryFn: async () =>
        (
          await Promise.all(
            ["received", "acknowledged"].map((status) =>
              fetchAll<"complaints", Complaint>(
                "complaints",
                "/api/complaints",
                { status }
              )
            )
          )
        ).flat(),
    }),
  openDataRequests: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "data-requests", "open"],
      queryFn: async () =>
        (
          await Promise.all(
            ["received", "in_progress"].map((status) =>
              fetchAll<"data_requests", DataRequest>(
                "data_requests",
                "/api/data-requests",
                { status }
              )
            )
          )
        ).flat(),
    }),
  breaches: () =>
    queryOptions({
      ...live,
      queryKey: ["home", "breaches"],
      queryFn: async () =>
        (await apiFetch<{ breaches: Array<DataBreach> }>("/api/data-breaches"))
          .breaches,
    }),
  visit: (id: string) =>
    queryOptions({
      retry,
      queryKey: ["home", "visit", id],
      queryFn: async () =>
        (await apiFetch<{ visit: Visit }>(`/api/visits/${id}`)).visit,
    }),
  appointments: () =>
    queryOptions({
      retry,
      queryKey: ["home", "appointments"],
      queryFn: async () =>
        (
          await apiFetch<{ appointments: Array<Appointment> }>(
            "/api/me/appointments"
          )
        ).appointments,
    }),
}

async function fetchPages<TPage extends { next_cursor: string | null }>(
  path: string,
  params: Record<string, string> = {}
) {
  const pages: Array<TPage> = []
  let cursor: string | null = null
  do {
    const query = new URLSearchParams({ ...params, limit: "100" })
    if (cursor) query.set("cursor", cursor)
    const page: TPage = await apiFetch(`${path}?${query}`)
    pages.push(page)
    cursor = page.next_cursor
  } while (cursor)
  return pages
}

/** Every page of a list, which the API returns under `name`. */
async function fetchAll<TName extends string, TItem>(
  name: TName,
  path: string,
  params?: Record<string, string>
) {
  const pages = await fetchPages<
    Record<TName, Array<TItem>> & { next_cursor: string | null }
  >(path, params)
  return pages.flatMap((page): Array<TItem> => page[name])
}

/** Nothing for a visit with only a week, which isn't on any day. */
function visitEntry(visit: Visit): Array<DayEntry> {
  const { id, patient, starts_at, status } = visit
  if (!starts_at || status === "planned") return []
  return [
    {
      id,
      kind: visit.kind,
      patient,
      staff: visit.covering_doctor ?? visit.doctor,
      isCovering: visit.covering_doctor !== null,
      status,
      starts_at,
      ends_at: visit.ends_at,
      isUnanswered: status === "booked" && visit.patient_choice === "waiting",
    },
  ]
}

function sessionEntry(session: TherapySession): DayEntry {
  const { id, patient, starts_at, status } = session
  return {
    id,
    kind: session.is_assessment_only ? "assessment" : "therapy_session",
    patient,
    staff: session.covering_therapist ?? session.therapist,
    isCovering: session.covering_therapist !== null,
    status: status === "recorded" ? "completed" : status,
    starts_at,
    ends_at: session.ends_at,
    isUnanswered: false,
  }
}

export const useAccess = () => useQuery(homeQueries.access())

export const useUploadAdvanceWish = () =>
  useMutation({
    mutationFn: async (file: File) => {
      const response = await authFetch("/api/advance-wish-files", {
        method: "POST",
        body: file,
      })
      if (!response.ok) throw await apiError(response)
      return ((await response.json()) as { file_id: string }).file_id
    },
  })

export function errorMessage(error: unknown) {
  if (!(error instanceof ApiError)) {
    return "Không kết nối được máy chủ. Hãy thử lại sau."
  }
  return (
    Object.values(error.errors ?? {})
      .at(0)
      ?.at(0) ?? error.message
  )
}

type Change = {
  method: "POST" | "PUT" | "PATCH" | "DELETE"
  path: string
  body?: Record<string, unknown>
}

/**
 * Changes something on the page, then loads the page again: also after a refusal, which means that it is out of date.
 * It waits for `onDone`, so a page that this account may no longer open can be left first.
 */
export function useChange<TAnswer>({
  success,
  onDone,
}: {
  success?: string
  onDone?: (answer: TAnswer) => void | Promise<void>
} = {}) {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: ({ method, path, body }: Change) =>
      apiFetch<TAnswer>(path, { method, body: body && JSON.stringify(body) }),
    onSuccess: (answer) => {
      if (success) toast.success(success)
      return onDone?.(answer)
    },
    onSettled: () => {
      void queryClient.invalidateQueries({ queryKey: homeKeys.all })
    },
  })
}

export const isTherapy = ({ kind }: Pick<DayEntry, "kind">) =>
  kind === "therapy_session" || kind === "assessment"

const useRecordOn = (action: "check-in" | "absence") => {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (entry: DayEntry) =>
      apiFetch(
        `/api/${isTherapy(entry) ? "therapy-sessions" : "visits"}/${entry.id}/${action}`,
        { method: "PUT" }
      ),
    onSettled: () => queryClient.invalidateQueries({ queryKey: homeKeys.all }),
  })
}

/** Checks a patient in for a visit or a therapy session. */
export const useCheckIn = () => useRecordOn("check-in")

/** Records that they didn't come. The API then has the reception phone them. */
export const useMarkMissed = () => useRecordOn("absence")

export function useReadNotification() {
  const queryClient = useQueryClient()

  return useMutation({
    mutationFn: (id: string) =>
      apiFetch(`/api/me/notifications/${id}/read`, { method: "PUT" }),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: homeKeys.notifications }),
  })
}
