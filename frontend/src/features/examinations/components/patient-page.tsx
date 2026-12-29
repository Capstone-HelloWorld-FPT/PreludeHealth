import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { TriangleAlertIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Fact,
  Group,
  Loaded,
  WorkPage,
  ageOf,
  formatBirthDate,
  formatMoment,
  sideLabels,
  stageLabels,
  strokeTypeLabels,
} from "@/features/home"
import type { Access } from "@/features/home"
import { openEpisode, patientQueries } from "@/features/patients"
import type { Patient } from "@/features/patients"
import { RoadmapSection } from "@/features/training"

import { examinationQueries } from "../api/examinations"
import type { Examination } from "../api/examinations"
import { answerLabels, factors, regionLabels, timeStageLabels } from "../labels"
import { Closure, EndTreatment, TreatmentState } from "./closure"
import { ExaminationForm } from "./examination-form"

/** What doctors found out about one patient. `examines` starts a new examination at once. */
export function PatientPage({
  patientId,
  examines,
}: {
  patientId: string
  examines: boolean
}) {
  return (
    <WorkPage
      title="Người bệnh"
      needs={["patients.roadmaps.view", "patients.roadmaps.view_all"]}
    >
      {(access, user) => (
        <Content
          patientId={patientId}
          access={access}
          accountId={user.id}
          examines={examines}
        />
      )}
    </WorkPage>
  )
}

function Content({
  patientId,
  access,
  accountId,
  examines,
}: {
  patientId: string
  access: Access
  accountId: number
  examines: boolean
}) {
  const patient = useQuery(patientQueries.detail(patientId))
  return (
    <div className="mt-6">
      <Loaded query={patient}>
        {(found) => (
          <>
            <h2 className="px-3 text-xl font-semibold">{found.full_name}</h2>
            <p className="px-3 text-sm text-muted-foreground">
              {[
                found.date_of_birth &&
                  `${ageOf(found.date_of_birth)} tuổi · ${formatBirthDate(found.date_of_birth)}`,
                openEpisode(found)?.doctor?.full_name,
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
            <Examinations
              patient={found}
              access={access}
              accountId={accountId}
              examines={examines}
            />
          </>
        )}
      </Loaded>
    </div>
  )
}

function Examinations({
  patient,
  access,
  accountId,
  examines,
}: {
  patient: Patient
  access: Access
  accountId: number
  examines: boolean
}) {
  const navigate = useNavigate()
  const [isExamining, setIsExamining] = useState(examines)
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

  return (
    <Loaded query={examinations}>
      {(list) => {
        // The form starts from the last examination and closes a visit, so both must be known.
        if (isExamining && seesVisits && !visits.data) {
          return <Loaded query={visits}>{() => null}</Loaded>
        }
        if (isExamining && seesVisits && (isMain || covered)) {
          return (
            <ExaminationForm
              episodeId={episode.id}
              visitId={visit?.id}
              isMain={isMain}
              last={list.at(0)}
              onCancel={close}
              onDone={async () => {
                // A covering doctor sees the patient only until the visit is over.
                if (isMain) close()
                else await navigate({ to: "/home" })
              }}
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
            <RoadmapSection
              patient={patient}
              episodeId={episode.id}
              doctorId={active?.doctor?.id}
              accountId={accountId}
              nodes={access.nodes}
              ordersAssessment={ordersAssessment}
            />
            <Group
              title="Lần khám"
              count={list.length}
              actions={
                seesVisits &&
                (isMain || covered) && (
                  <Button
                    size="sm"
                    onClick={() => {
                      setOrdersAssessment(false)
                      setIsExamining(true)
                    }}
                  >
                    Khám mới
                  </Button>
                )
              }
            >
              {list.length === 0 && <EmptyState title="Chưa có lần khám nào" />}
              {list.map((examination, i) => (
                <ExaminationDetails
                  key={examination.id}
                  examination={examination}
                  isLatest={i === 0}
                />
              ))}
            </Group>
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

const stageStatusLabels: Record<string, string> = {
  proposed: "đề xuất",
  rejected: "bị từ chối",
}

function ExaminationDetails({
  examination,
  isLatest,
}: {
  examination: Examination
  isLatest: boolean
}) {
  const {
    onset_at,
    clinical_stage,
    clinical_stage_status,
    outpatient_fitness: fitness,
  } = examination
  const scores = [
    ["NIHSS", examination.nihss],
    ["mRS", examination.mrs],
    ["Barthel", examination.barthel],
  ].filter(([, score]) => score !== null)

  return (
    <details open={isLatest}>
      <summary className="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-2 rounded-lg px-3 py-1.5 text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        {examination.is_emergency && (
          <TriangleAlertIcon
            role="img"
            aria-label="Khẩn cấp"
            className="size-4 text-destructive"
          />
        )}
        <span className="font-medium">
          {formatMoment(examination.recorded_at)}
        </span>
        <span className="text-muted-foreground">
          {examination.recorded_by.full_name}
        </span>
      </summary>
      <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
        <Fact label="Chẩn đoán">
          {examination.diagnosis}
          {!examination.is_stroke && " (không phải đột quỵ)"}
        </Fact>
        {examination.is_emergency && (
          <Fact label="Khẩn cấp">
            <span className="font-medium text-destructive">
              {examination.is_new_stroke_suspected
                ? "Nghi đột quỵ mới"
                : "Đột quỵ dưới 24 giờ"}
            </span>
          </Fact>
        )}
        {examination.stroke_type && (
          <Fact label="Loại">{strokeTypeLabels[examination.stroke_type]}</Fact>
        )}
        {examination.affected_side && (
          <Fact label="Bên bị ảnh hưởng">
            {sideLabels[examination.affected_side]}
          </Fact>
        )}
        {onset_at && (
          <Fact label="Khởi phát">
            {formatMoment(onset_at)}
            {examination.onset_estimated && " (ước tính)"}
          </Fact>
        )}
        {examination.time_stage && (
          <Fact label="Thời gian từ khởi phát">
            {timeStageLabels[examination.time_stage]}
          </Fact>
        )}
        {clinical_stage && (
          <Fact label="Giai đoạn lâm sàng">
            {stageLabels[clinical_stage]}
            {clinical_stage_status &&
              clinical_stage_status !== "confirmed" &&
              ` (${stageStatusLabels[clinical_stage_status] ?? clinical_stage_status})`}
          </Fact>
        )}
        {examination.stage_reason && (
          <Fact label="Ghi chú giai đoạn">{examination.stage_reason}</Fact>
        )}
        {scores.length > 0 && (
          <Fact label="Thang điểm">
            {scores.map(([name, score]) => `${name} ${score}`).join(" · ")}
          </Fact>
        )}
        <Fact label="Điều trị ngoại trú">
          {fitness
            ? `${fitness.is_fit ? "An toàn" : "Không an toàn"}: ${fitness.reason}`
            : "Chưa quyết định"}
        </Fact>
        {fitness && fitness.comorbidities.length > 0 && (
          <Fact label="Bệnh kèm theo">{fitness.comorbidities.join("\n")}</Fact>
        )}
        {fitness && fitness.current_medicines.length > 0 && (
          <Fact label="Thuốc đang dùng">
            {fitness.current_medicines.join("\n")}
          </Fact>
        )}
        {fitness && (
          <Fact label="Giấy ra viện">
            {fitness.discharge_paper_issuer
              ? [
                  fitness.discharge_paper_issuer,
                  fitness.discharge_paper_date &&
                    formatBirthDate(fitness.discharge_paper_date),
                ]
                  .filter(Boolean)
                  .join(", ")
              : `Không có${fitness.no_discharge_paper_reason ? `: ${fitness.no_discharge_paper_reason}` : ""}`}
          </Fact>
        )}
      </dl>
      <ul className="grid gap-x-6 px-3 pb-2 text-sm sm:grid-cols-2">
        {factors.map(({ code, label }) => {
          const finding = examination.findings.find(
            (it) => it.factor_code === code
          )
          return (
            <li key={code} className="flex justify-between gap-4 border-t py-2">
              {label}
              <span
                className={finding ? "font-medium" : "text-muted-foreground"}
              >
                {finding
                  ? (answerLabels[finding.answer] ?? finding.answer)
                  : "Chưa rõ"}
                {finding?.body_region &&
                  `, ${(regionLabels[finding.body_region] ?? finding.body_region).toLowerCase()}`}
              </span>
            </li>
          )
        })}
      </ul>
    </details>
  )
}
