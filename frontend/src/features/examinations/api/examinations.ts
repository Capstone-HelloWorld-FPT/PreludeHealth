import { queryOptions, useMutation } from "@tanstack/react-query"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import { clinicToday, homeKeys, retry } from "@/features/home"
import type {
  AffectedSide,
  ClinicalStage,
  Closure,
  Person,
  StrokeType,
  TimeStage,
  Visit,
} from "@/features/home"

export type Answer = "yes" | "no"

export type Finding = {
  factor_code: string
  answer: string
  body_region: string | null
  grade: number | null
}

export type Fitness = {
  is_fit: boolean
  reason: string
  comorbidities: Array<string>
  current_medicines: Array<string>
  discharge_paper_file_id: string | null
  discharge_paper_issuer: string | null
  discharge_paper_date: string | null
  no_discharge_paper_reason: string | null
  decided_by: Person
  decided_at: string
}

export type Examination = {
  id: string
  version_no: number
  is_unseen?: boolean
  diagnosis: string
  is_stroke: boolean
  stroke_type: StrokeType | null
  affected_side: AffectedSide | null
  onset_at: string | null
  onset_estimated: boolean
  onset_hour_unknown: boolean
  is_new_stroke_suspected: boolean
  /** A new stroke is suspected, or it began less than a day before. */
  is_emergency: boolean
  nihss: number | null
  mrs: number | null
  barthel: number | null
  fim: number | null
  time_stage: TimeStage | null
  time_stage_source: "auto" | "override" | null
  time_stage_reason: string | null
  is_time_stage_uncertain: boolean
  time_stage_proposal: {
    time_stage: TimeStage
    reason: string | null
    status: "proposed" | "confirmed" | "rejected"
  } | null
  clinical_stage: ClinicalStage | null
  /** A covering doctor's stage waits for the main doctor. */
  clinical_stage_status: "proposed" | "confirmed" | "rejected" | null
  stage_reason: string | null
  /** What isn't here is unknown. */
  findings: Array<Finding>
  outpatient_fitness: Fitness | null
  recorded_by: Person
  recorded_at: string
}

export type TreatmentGoals = {
  id: string
  version_no: number
  status: "proposed" | "confirmed"
  patient_wish: string
  goals: Array<{
    id: string
    activity: string
    measure: string
    review_on: string
  }>
  recorded_by: Person
  recorded_at: string
}

export function seeExamination(id: string) {
  return apiFetch(`/api/examinations/${id}/view`, { method: "PUT" })
}

export const examinationQueries = {
  list: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "examinations", episodeId],
      queryFn: () =>
        apiFetch<{
          examinations: Array<Examination>
          fitness_in_force: Fitness | null
        }>(`/api/episodes/${episodeId}/examinations`),
    }),
  goals: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "treatment-goals", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ treatment_goals: Array<TreatmentGoals> }>(
            `/api/episodes/${episodeId}/treatment-goals`
          )
        ).treatment_goals,
    }),
  /** How the treatment ended, or how somebody tried to end it. */
  closure: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "closure", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ closure: Closure | null }>(
            `/api/episodes/${episodeId}/closure`
          )
        ).closure,
    }),
  /** The visits that the patient is at the clinic for now. */
  visitsNow: (patientId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "visits-now", patientId],
      queryFn: async () => {
        const today = clinicToday()
        const query = new URLSearchParams({
          from: today,
          to: today,
          patient_id: patientId,
          status: "checked_in",
        })
        return (
          await apiFetch<{ visits: Array<Visit> }>(`/api/visits?${query}`)
        ).visits
      },
    }),
}

export const useUploadDischargePaper = () =>
  useMutation({
    mutationFn: async (file: File) => {
      const response = await authFetch("/api/discharge-paper-files", {
        method: "POST",
        body: file,
      })
      if (!response.ok) throw await apiError(response)
      return ((await response.json()) as { file_id: string }).file_id
    },
  })
