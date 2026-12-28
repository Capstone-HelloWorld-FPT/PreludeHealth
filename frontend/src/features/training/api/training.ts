import { queryOptions, useMutation } from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import { homeKeys, retry } from "@/features/home"
import type { ExerciseResult, Person, TherapyOrder } from "@/features/home"

export type Citation = {
  passage_id: number
  document_title: string
  document_number: string
  heading: string
  quote: string
  page: number | null
}

export type RoadmapItem = {
  id: string
  technique_id: string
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
}

export type Roadmap = {
  id: string
  version_no: number
  status: "draft" | "approved" | "rejected" | "outdated" | "archived"
  items: Array<RoadmapItem>
  needs_review_at: string | null
  paused_at: string | null
  pause_reason: string | null
  created_at: string
}

export type ExerciseOption = {
  technique_id: string
  name: string
  reference: string
  usual_time: string
  group: "suitable" | "caution" | "missing_data" | "not_yet" | "locked"
  reasons: Array<string>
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

export type SessionWork = {
  id: string
  episode_id: string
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
        apiFetch<{ roadmap: Roadmap | null; is_treatment_agreed: boolean }>(
          `/api/episodes/${episodeId}/roadmap`
        ),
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
        apiFetch<{ blocked: string | null; options: Array<ExerciseOption> }>(
          `/api/episodes/${episodeId}/exercise-options`
        ),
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
