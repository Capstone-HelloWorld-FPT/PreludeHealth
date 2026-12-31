import { queryOptions, useMutation } from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type {
  AffectedSide,
  DroppedSuggestion,
  ExerciseResult,
  Limb,
  Person,
  StrokeType,
  TherapyOrder,
  Title,
  UnwellAlert,
} from "@/features/home"
import type { EpisodeOrder } from "@/features/patients"

export type Citation = {
  passage_id: number
  document_title: string
  document_number: string
  heading: string
  quote: string
  page: number | null
  is_in_force: boolean
}

export type RoadmapItem = {
  id: string
  technique_id: string
  body_region: Limb | ""
  name: string
  skill: TherapyOrder["skill"]
  group: "suitable" | "caution" | null
  dose: string | null
  frequency: string | null
  stop_signs: string | null
  safety_note: string | null
  is_home: boolean
  /** From 1 for Monday to 7 for Sunday. */
  home_days: Array<number>
  home_times_per_day: number | null
  home_support: string | null
  home_stop_when: string | null
  is_locked: boolean
  citations: Array<Citation>
  is_doctor_added: boolean
  is_self_checked: boolean
  origin: "ai" | "doctor"
  ai_reason?: string
}

export type Roadmap = {
  id: string
  version_no: number
  name?: string
  status:
    "draft" | "approved" | "rejected" | "outdated" | "archived" | "superseded"
  items: Array<RoadmapItem>
  dropped_suggestions?: Array<DroppedSuggestion>
  has_newer_examination?: boolean
  needs_review_at: string | null
  paused_at: string | null
  pause_reason: string | null
  created_at: string
}

export type ClinicRefusal = {
  decision: "refused" | "withdrawn"
  decided_at: string
  reason?: string
}

export type ExerciseOption = {
  technique_id: string
  body_region: Limb | ""
  name: string
  procedure_number: string
  reference: string
  usual_time: string
  group: "suitable" | "caution" | "missing_data" | "not_yet" | "locked"
  reasons: Array<string>
  not_stated: Array<"locks" | "cautions">
  needs_self_check: boolean
  prerequisites: Array<string>
  step: number
  has_order_basis: boolean
}

export type DraftOptions = {
  missing: Array<{ code: string; message: string }>
  options: Array<ExerciseOption>
  carried_items: Array<RoadmapItem>
}

export type Result = {
  id: string
  item_id: string
  name: string
  result: ExerciseResult
  reason: string | null
  done_on: string
  is_home: boolean
  recorded_by: Person
}

export type Score = {
  id: string
  barthel: number
  fim: number | null
  /** Null for a score from an examination. */
  order_id: string | null
  recorded_by: Person
  recorded_by_title?: Title | null
  recorded_at: string
}

export type Assessment = {
  order: EpisodeOrder & { episode_id: string }
  /** Null until a doctor examined the patient. */
  diagnosis: {
    diagnosis: string
    is_stroke: boolean
    stroke_type: StrokeType | null
    affected_side: AffectedSide | null
    recorded_by: Person
    recorded_at: string
  } | null
  /** Null until somebody scored the patient for this order. */
  score: Score | null
  may_score: boolean
}

export type SessionWork = {
  id: string
  episode_id: string
  order_id: string
  patient: { id: string; full_name: string; date_of_birth: string | null }
  starts_at: string
  status:
    "booked" | "checked_in" | "recorded" | "not_done" | "missed" | "cancelled"
  is_assessment_only: boolean
  /** Why no exercise may be done now. */
  blocked: string | null
  exercises: Array<RoadmapItem>
  systolic: number | null
  diastolic: number | null
  pulse: number | null
  note: string | null
  results: Array<Result>
  may_record: boolean
}

export const trainingQueries = {
  /** The roadmap in use, never a draft. */
  current: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "roadmap", episodeId],
      queryFn: () =>
        apiFetch<{
          roadmap: Roadmap | null
          is_treatment_agreed: boolean
          clinic_refusal?: ClinicRefusal
        }>(`/api/episodes/${episodeId}/roadmap`),
    }),
  versions: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "roadmap", episodeId, "versions"],
      queryFn: async () =>
        (
          await apiFetch<{ versions: Array<Roadmap> }>(
            `/api/episodes/${episodeId}/roadmap-versions`
          )
        ).versions,
    }),
  options: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "exercise-options", episodeId],
      queryFn: () =>
        apiFetch<DraftOptions>(`/api/episodes/${episodeId}/exercise-options`),
    }),
  sources: (episodeId: string, techniqueIds: Array<string>) =>
    queryOptions({
      retry,
      queryKey: [
        ...homeKeys.all,
        "exercise-sources",
        episodeId,
        ...techniqueIds,
      ],
      queryFn: async () =>
        (
          await apiFetch<{
            sources: Array<{
              technique_id: string
              citations: Array<Citation>
            }>
          }>(
            `/api/episodes/${episodeId}/exercise-sources?technique_ids=${techniqueIds.join(",")}`
          )
        ).sources,
    }),
  results: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "exercise-results", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ results: Array<Result> }>(
            `/api/episodes/${episodeId}/exercise-results`
          )
        ).results,
    }),
  /** Newest first. */
  scores: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "scores", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ scores: Array<Score> }>(
            `/api/episodes/${episodeId}/scores`
          )
        ).scores,
    }),
  /** The newest reports of feeling unwell, also those that were only recorded. */
  reports: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "reports", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ alerts: Array<UnwellAlert> }>(
            `/api/episodes/${episodeId}/alerts`
          )
        ).alerts,
    }),
  assessment: (orderId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "assessment", orderId],
      queryFn: async () =>
        (
          await apiFetch<{ assessment: Assessment }>(
            `/api/therapy-orders/${orderId}/assessment`
          )
        ).assessment,
    }),
  session: (id: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "session-work", id],
      queryFn: async () =>
        (
          await apiFetch<{ session: SessionWork }>(
            `/api/therapy-sessions/${id}/work`
          )
        ).session,
    }),
}

/** Stores the signed paper, and answers the ID that its consent names. */
export const useUploadConsent = () =>
  useMutation({
    mutationFn: async (file: File) => {
      const response = await authFetch("/api/treatment-consent-files", {
        method: "POST",
        body: file,
      })
      if (!response.ok) throw await apiError(response)
      return ((await response.json()) as { file_id: string }).file_id
    },
  })
