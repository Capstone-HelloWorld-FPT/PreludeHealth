import {
  infiniteQueryOptions,
  keepPreviousData,
  queryOptions,
  useMutation,
} from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { Person, TherapyOrder } from "@/features/home"

export type Sex = "male" | "female" | "intersex"

/** Who decides about the treatment now. */
export type DecisionMaker = {
  kind: "patient" | "representative" | "temporary_signer" | "clinic" | "nobody"
  name: string | null
  is_capacity_pending: boolean
  may_consent_to_data: boolean
  relationship?: string | null
  phone?: string | null
}

export type AppointmentNote = {
  kind: "first" | "follow_up" | "review" | "therapy_session"
  starts_at: string
  staff: Person
}

export type CapacityAssessment = {
  id: string
  can_decide: boolean
  reason: string
  assessed_by: Person
  assessed_at: string
}

export type RepresentativeKind =
  "patient_chosen" | "family_chosen" | "legal" | "organization"

export type PaperKind =
  | "patient_letter"
  | "family_letter"
  | "power_of_attorney"
  | "birth_certificate"
  | "guardianship_decision"
  | "court_decision"
  | "organization_letter"

export type Representative = {
  id: string
  kind: RepresentativeKind | null
  paper_kind: PaperKind | null
  full_name: string
  has_account: boolean
  has_papers: boolean
  ended_at: string | null
}

export type Patient = {
  id: string
  full_name: string
  first_name: string
  middle_name: string | null
  last_name: string
  /** YYYY-MM-DD */
  date_of_birth: string | null
  biological_sex: Sex | null
  phone: string | null
  contact_name: string | null
  contact_kind: "relative" | "volunteer" | null
  /** Whether they agreed to use the application. */
  uses_app: boolean
  has_account: boolean
  /** Whether they still have to set the first password. Only in the detail. */
  is_awaiting_activation?: boolean
  /** What they sign in with. Only in the detail. */
  account_email?: string
  decision_maker?: DecisionMaker
  appointments?: {
    next: AppointmentNote | null
    last: AppointmentNote | null
  }
  /** Newest first. */
  episodes: Array<{
    id: string
    status: "admitted" | "discharged" | "cancelled"
    admitted_at: string
    closed_at: string | null
    /** Set while a hospital stay interrupts the treatment. */
    hospitalized_at: string | null
    /** Whether it is about to end. Nothing can be booked then. */
    is_closing: boolean
    doctor: Person | null
  }>
}

export type Doctor = Person & {
  patients: number
  max_patients: number
  is_working: boolean
}

export type EpisodeOrder = TherapyOrder & {
  status: "waiting" | "assigned" | "completed" | "cancelled"
  therapist: Person | null
  doctor: Person
  assigned_at?: string | null
  ended_at?: string | null
}

export type FreeSlot = {
  staff: Person
  shift_id: string
  starts_at: string
  ends_at: string
}

/** The episode being treated now. */
export const openEpisode = (patient: Patient) =>
  patient.episodes.find((episode) => episode.status === "admitted")

export const patientQueries = {
  list: (search: string) =>
    infiniteQueryOptions({
      retry,
      queryKey: [...homeKeys.all, "patients", search],
      queryFn: ({ pageParam }) => {
        const query = new URLSearchParams({ limit: "50" })
        if (search) query.set("q", search)
        if (pageParam) query.set("cursor", pageParam)
        return apiFetch<{
          patients: Array<Patient>
          next_cursor: string | null
        }>(`/api/patients?${query}`)
      },
      initialPageParam: "",
      getNextPageParam: (page) => page.next_cursor,
      placeholderData: keepPreviousData,
    }),
  detail: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "patient", id],
      queryFn: async () =>
        (await apiFetch<{ patient: Patient }>(`/api/patients/${id}`)).patient,
    }),
  /** Newest first. */
  assessments: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "patient", id, "capacity-assessments"],
      queryFn: async () =>
        (
          await apiFetch<{ capacity_assessments: Array<CapacityAssessment> }>(
            `/api/patients/${id}/capacity-assessments`
          )
        ).capacity_assessments,
    }),
  /** Newest first. */
  representatives: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "patient", id, "representatives"],
      queryFn: async () =>
        (
          await apiFetch<{ representatives: Array<Representative> }>(
            `/api/patients/${id}/representatives`
          )
        ).representatives,
    }),
  doctors: () =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "doctors"],
      queryFn: async () =>
        (await apiFetch<{ doctors: Array<Doctor> }>("/api/doctors")).doctors,
    }),
  /** Newest first. */
  orders: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "orders", "episode", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ orders: Array<EpisodeOrder> }>(
            `/api/therapy-orders?episode_id=${episodeId}&limit=100`
          )
        ).orders,
    }),
  /** Every doctor's, without a staff member. */
  freeSlots: (date: string, staffId?: number) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "free-slots", date, staffId ?? null],
      queryFn: async () => {
        const query = new URLSearchParams({ date })
        if (staffId) query.set("staff_id", String(staffId))
        return (
          await apiFetch<{ slots: Array<FreeSlot> }>(`/api/free-slots?${query}`)
        ).slots
      },
    }),
}

async function storePaper(path: string, file: File) {
  const response = await authFetch(path, { method: "POST", body: file })
  if (!response.ok) throw await apiError(response)
  return ((await response.json()) as { file_id: string }).file_id
}

export const useUploadPapers = () =>
  useMutation({
    mutationFn: async (papers: { paperFile: File; identityFile: File }) => ({
      paper_file_id: await storePaper(
        "/api/representative-paper-files",
        papers.paperFile
      ),
      identity_file_id: await storePaper(
        "/api/identity-paper-files",
        papers.identityFile
      ),
    }),
  })
