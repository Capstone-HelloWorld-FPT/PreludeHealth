import { useQuery } from "@tanstack/react-query"

import type { Access } from "@/features/home"
import { openEpisode } from "@/features/patients"
import type { Patient } from "@/features/patients"

import { examinationQueries } from "../api/examinations"

/** What the reader is to this patient: their main doctor, or covering today. */
export function useTreatingDoctor(
  patient: Patient,
  access: Access,
  accountId: number
) {
  const active = openEpisode(patient)
  const seesVisits =
    active !== undefined && access.nodes.includes("patients.visits.manage")
  const visits = useQuery({
    ...examinationQueries.visitsNow(patient.id),
    enabled: seesVisits,
  })
  const isMain = active?.doctor?.id === accountId
  const covered = visits.data?.find(
    (visit) => visit.covering_doctor?.id === accountId
  )
  const mayOpenPaper =
    isMain ||
    covered !== undefined ||
    access.nodes.includes("patients.roadmaps.view_all")
  return { active, seesVisits, visits, isMain, covered, mayOpenPaper }
}
