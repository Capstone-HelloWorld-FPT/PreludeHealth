import { useState } from "react"
import { flushSync } from "react-dom"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  BackLink,
  Group,
  GroupNote,
  Loaded,
  WorkPage,
  ageOf,
  dayOf,
  formatBirthDate,
  patientsLabel,
  titled,
} from "@/features/home"
import type { Access } from "@/features/home"
import {
  CapacityForm,
  CapacityHistory,
  openEpisode,
  patientQueries,
} from "@/features/patients"
import type { Patient } from "@/features/patients"
import { RoadmapSection } from "@/features/training"

import { examinationQueries } from "../api/examinations"
import type { Examination } from "../api/examinations"
import { Closure, EndTreatment, TreatmentState } from "./closure"
import { EmergencyPanel } from "./emergency-panel"
import { ExaminationDetails } from "./examination-details"
import { ExaminationForm } from "./examination-form"
import { TreatmentGoals } from "./treatment-goals"

type Emergency = { examination: Examination; isMain: boolean }

/** What doctors found out about one patient. `examines` starts a new examination at once. */
export function PatientPage({
  patientId,
  examines,
}: {
  patientId: string
  examines: boolean
}) {
  const navigate = useNavigate()
  const [emergency, setEmergency] = useState<Emergency | null>(null)
  const [mayStillExamine, setMayStillExamine] = useState(examines)

  // A covering doctor sees the patient only until the visit is over.
  const leave = (isMain: boolean) => {
    if (!isMain) return navigate({ to: "/home" })
    setMayStillExamine(false)
    setEmergency(null)
    return navigate({
      to: "/patients/$patientId",
      params: { patientId },
      replace: true,
    })
  }

  return (
    <WorkPage
      title="Hồ sơ người bệnh"
      needs={["patients.roadmaps.view", "patients.roadmaps.view_all"]}
    >
      {(access, user) =>
        emergency ? (
          <EmergencyPanel
            examinationId={emergency.examination.id}
            isMain={emergency.isMain}
            onDone={() => void leave(emergency.isMain)}
          />
        ) : (
          <Content
            patientId={patientId}
            access={access}
            accountId={user.id}
            examines={mayStillExamine}
            onEmergency={(found) => flushSync(() => setEmergency(found))}
          />
        )
      }
    </WorkPage>
  )
}

function Content({
  patientId,
  access,
  accountId,
  examines,
  onEmergency,
}: {
  patientId: string
  access: Access
  accountId: number
  examines: boolean
  onEmergency: (found: Emergency) => void
}) {
  const patient = useQuery(patientQueries.detail(patientId))
  return (
    <div className="mt-6">
      <BackLink to="/patients" label={patientsLabel(access.nodes)} />
      <Loaded query={patient}>
        {(found) => {
          const mainDoctor = openEpisode(found)?.doctor?.full_name
          return (
            <>
              <h2 className="px-3 text-xl font-semibold">{found.full_name}</h2>
              <p className="px-3 text-sm text-muted-foreground">
                {[
                  found.date_of_birth &&
                    `${ageOf(found.date_of_birth)} tuổi · Sinh ngày ${formatBirthDate(found.date_of_birth)}`,
                  mainDoctor && `Bác sĩ chính: ${titled(mainDoctor, "doctor")}`,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
              <Examinations
                patient={found}
                access={access}
                accountId={accountId}
                examines={examines}
                onEmergency={onEmergency}
              />
            </>
          )
        }}
      </Loaded>
    </div>
  )
}

function Examinations({
  patient,
  access,
  accountId,
  examines,
  onEmergency,
}: {
  patient: Patient
  access: Access
  accountId: number
  examines: boolean
  onEmergency: (found: Emergency) => void
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [isExamining, setIsExamining] = useState(examines)
  const [isEmergency, setIsEmergency] = useState(false)
  const [ordersAssessment, setOrdersAssessment] = useState(false)
  const active = openEpisode(patient)
  const episode = active ?? patient.episodes.at(0)
  const seesVisits =
    active !== undefined && access.nodes.includes("patients.visits.manage")
  const examinations = useQuery({
    ...examinationQueries.list(episode?.id ?? ""),
    enabled: episode !== undefined,
  })
  const visits = useQuery({
    ...examinationQueries.visitsNow(patient.id),
    enabled: seesVisits,
  })

  if (!episode) return <EmptyState title="Chưa có đợt điều trị" />

  // Reloading the page must not open the form again.
  const close = () => {
    setIsExamining(false)
    setIsEmergency(false)
    void navigate({
      to: "/patients/$patientId",
      params: { patientId: patient.id },
      replace: true,
    })
  }
  const isMain = active?.doctor?.id === accountId
  const covered = visits.data?.find(
    (visit) => visit.covering_doctor?.id === accountId
  )
  const visit =
    covered ?? (isMain ? visits.data?.find((it) => !it.covering_doctor) : null)

  const reloadPatient = async () => {
    const { queryKey } = patientQueries.detail(patient.id)
    await queryClient.invalidateQueries({ queryKey })
  }
  const examine = () => {
    setOrdersAssessment(false)
    setIsExamining(true)
  }

  return (
    <Loaded query={examinations}>
      {({ examinations: list, fitness_in_force: fitness }) => {
        // The form starts from the last examination and closes a visit, so both must be known.
        if (isExamining && seesVisits && !visits.data) {
          return <Loaded query={visits}>{() => null}</Loaded>
        }
        if (isExamining && seesVisits && (isMain || covered)) {
          if (patient.decision_maker?.is_capacity_pending && !isEmergency) {
            return (
              <CapacityForm
                patientId={patient.id}
                onEmergency={() => setIsEmergency(true)}
                onDone={reloadPatient}
                onCancel={close}
              />
            )
          }
          return (
            <ExaminationForm
              episodeId={episode.id}
              visitId={visit?.id}
              isMain={isMain}
              last={list.at(0)}
              fitness={fitness ?? undefined}
              lastFitness={
                list.find((it) => it.outpatient_fitness)?.outpatient_fitness ??
                undefined
              }
              onCancel={close}
              onDone={async () => {
                // A covering doctor sees the patient only until the visit is over.
                if (isMain) close()
                else await navigate({ to: "/home" })
              }}
              onEmergency={(examination) =>
                onEmergency({ examination, isMain })
              }
              onSavedToAssess={
                isMain &&
                access.nodes.includes("patients.therapy_orders.manage")
                  ? () => {
                      setOrdersAssessment(true)
                      close()
                    }
                  : undefined
              }
            />
          )
        }
        return (
          <>
            {active && <TreatmentState episode={active} isMain={isMain} />}
            {patient.decision_maker?.is_capacity_pending && (
              <GroupNote isAlert>
                Cần đánh giá khả năng tự quyết của người bệnh ở lần khám tới.
              </GroupNote>
            )}
            <RoadmapSection
              patient={patient}
              episodeId={episode.id}
              doctorId={active?.doctor?.id}
              accountId={accountId}
              nodes={access.nodes}
              ordersAssessment={ordersAssessment}
              onExamine={seesVisits && isMain ? examine : undefined}
            />
            <Group
              title="Lần khám"
              count={list.length}
              actions={
                seesVisits &&
                (isMain || covered) && (
                  <Button size="sm" onClick={examine}>
                    Khám mới
                  </Button>
                )
              }
            >
              {list.length === 0 && <EmptyState title="Chưa có lần khám nào" />}
              {fitness && (
                <GroupNote>
                  {fitness.is_fit
                    ? "Đủ điều kiện điều trị ngoại trú"
                    : "Chưa đủ điều kiện điều trị ngoại trú"}
                  : {fitness.reason} (
                  {titled(fitness.decided_by.full_name, "doctor")},{" "}
                  {formatBirthDate(dayOf(fitness.decided_at))})
                </GroupNote>
              )}
              {list.map((examination, i) => (
                <ExaminationDetails
                  key={examination.id}
                  examination={examination}
                  isLatest={i === 0}
                  mayOpenPaper={
                    isMain ||
                    covered !== undefined ||
                    access.nodes.includes("patients.roadmaps.view_all")
                  }
                />
              ))}
            </Group>
            <TreatmentGoals
              episodeId={episode.id}
              mayRecord={seesVisits && (isMain || covered !== undefined)}
              isMain={isMain}
              isExamined={list.length > 0}
            />
            {(isMain ||
              covered ||
              access.nodes.includes("patients.roadmaps.view_all")) && (
              <CapacityHistory patientId={patient.id} />
            )}
            {patient.episodes
              .filter(({ closed_at }) => closed_at)
              .map(({ id }) => (
                <Closure key={id} episodeId={id} />
              ))}
            {isMain && access.nodes.includes("patients.roadmaps.approve") && (
              <EndTreatment
                episode={active}
                onEnded={() => navigate({ to: "/home" })}
              />
            )}
          </>
        )
      }}
    </Loaded>
  )
}
