import { queryOptions } from "@tanstack/react-query"

import { apiFetch } from "@/features/auth"
import { clinicToday, homeKeys, retry } from "@/features/home"
import type { ClinicalStage, Closure, Person, Visit } from "@/features/home"

export type Answer = "yes" | "no"

export type Examination = {
  id: string
  version_no: number
  diagnosis: string
  is_stroke: boolean
  stroke_type: "ischemic" | "hemorrhagic" | "unknown" | null
  affected_side: "left" | "right" | "bilateral" | null
  onset_at: string | null
  onset_estimated: boolean
  is_new_stroke_suspected: boolean
  /** A new stroke is suspected, or it began less than a day before. */
  is_emergency: boolean
  nihss: number | null
  mrs: number | null
  barthel: number | null
  time_stage:
    "hyperacute" | "early_recovery" | "late_recovery" | "chronic" | null
  clinical_stage: ClinicalStage | null
  /** A covering doctor's stage waits for the main doctor. */
  clinical_stage_status: "proposed" | "confirmed" | "rejected" | null
  stage_reason: string | null
  /** What isn't here is unknown. */
  findings: Array<{
    factor_code: string
    answer: string
    body_region: string | null
  }>
  /** Null until the main doctor decided. */
  outpatient_fitness: {
    is_fit: boolean
    reason: string
    comorbidities: Array<string>
    current_medicines: Array<string>
    discharge_paper_issuer: string | null
    discharge_paper_date: string | null
    no_discharge_paper_reason: string | null
  } | null
  recorded_by: Person
  recorded_at: string
}

export const examinationQueries = {
  list: (episodeId: string) =>
    queryOptions({
      retry,
      queryKey: [...homeKeys.all, "examinations", episodeId],
      queryFn: async () =>
        (
          await apiFetch<{ examinations: Array<Examination> }>(
            `/api/episodes/${episodeId}/examinations`
          )
        ).examinations,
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
