import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  RequiredNote,
  BackLink,
  Fact,
  FormError,
  Group,
  GroupNote,
  Labelled,
  checkFields,
  errorMessage,
  Loaded,
  ReportButton,
  WorkPage,
  formatBirthDate,
  formatMoment,
  sideLabels,
  skillLabels,
  strokeTypeLabels,
  useChange,
  titled,
} from "@/features/home"

import { trainingQueries } from "../api/training"
import type { Assessment } from "../api/training"

/** Scores one patient for a doctor's order. A therapist who only does this sees nothing else of the record. */
export function AssessmentPage({ orderId }: { orderId: string }) {
  return (
    <WorkPage
      title="Lượng giá"
      needs={["patients.roadmaps.view", "patients.roadmaps.view_all"]}
    >
      {({ nodes }, user) => (
        <Content
          orderId={orderId}
          accountId={user.id}
          mayReport={nodes.includes("patients.therapy_sessions.record")}
        />
      )}
    </WorkPage>
  )
}

function Content({
  orderId,
  accountId,
  mayReport,
}: {
  orderId: string
  accountId: number
  mayReport: boolean
}) {
  const navigate = useNavigate()
  const query = useQuery(trainingQueries.assessment(orderId))
  const save = useChange({
    success: "Đã lưu điểm lượng giá.",
    onDone: () => leave(),
  })

  // Saving ends the therapist's access, so they leave before the page loads again.
  function leave() {
    const order = query.data?.order
    return !order || order.therapist?.id === accountId
      ? navigate({ to: "/home" })
      : navigate({
          to: "/patients/$patientId",
          params: { patientId: order.patient.id },
        })
  }

  const isScorable = Boolean(query.data?.may_score && !query.data.score)

  return (
    <div className="mt-6">
      <BackLink to="/home" label="Trang chủ" />
      {save.isError && !isScorable && (
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={() => save.reset()}>
              Đóng
            </Button>
          }
        >
          Điểm bạn vừa chấm chưa được lưu. {errorMessage(save.error)}
        </GroupNote>
      )}
      <Loaded query={query}>
        {(assessment) => {
          const { order, score, may_score: mayScore } = assessment
          const { patient } = order

          return (
            <>
              <div className="flex flex-wrap items-center gap-3 px-3">
                <div className="mr-auto">
                  <h2 className="text-xl font-semibold">{patient.full_name}</h2>
                  <p className="text-sm text-muted-foreground">
                    {[
                      patient.date_of_birth &&
                        `Sinh ${formatBirthDate(patient.date_of_birth)}`,
                      skillLabels[order.skill],
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </p>
                </div>
                {mayReport && order.status === "assigned" && (
                  <ReportButton episodeId={order.episode_id} />
                )}
              </div>
              <Diagnosis diagnosis={assessment.diagnosis} />
              {score ? (
                <Group title="Điểm lượng giá">
                  <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
                    <Fact label="Barthel">{score.barthel}</Fact>
                    <Fact label="FIM">{score.fim ?? "Không chấm"}</Fact>
                    <Fact label="Người thực hiện">
                      {titled(
                        score.recorded_by.full_name,
                        score.recorded_by_title
                      )}
                      , {formatMoment(score.recorded_at)}
                    </Fact>
                  </dl>
                </Group>
              ) : mayScore ? (
                <ScoreForm orderId={orderId} save={save} />
              ) : (
                <div className="mt-4">
                  <GroupNote>{whyNot(assessment)}</GroupNote>
                </div>
              )}
            </>
          )
        }}
      </Loaded>
    </div>
  )
}

function whyNot({ order, diagnosis }: Assessment) {
  if (!diagnosis) return "Chờ bác sĩ chẩn đoán và chỉ định."
  if (order.status === "cancelled") return "Chỉ định này đã hủy."
  if (order.status === "waiting") {
    return "Chỉ định này đang chờ phân công kỹ thuật viên."
  }
  return "Hiện bạn không thể chấm điểm cho chỉ định này."
}

function Diagnosis({ diagnosis }: Pick<Assessment, "diagnosis">) {
  if (!diagnosis) return null
  const { stroke_type: type, affected_side: side } = diagnosis
  return (
    <Group title="Chẩn đoán">
      <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
        <Fact label="Chẩn đoán">
          {diagnosis.diagnosis}
          {!diagnosis.is_stroke && " (không phải đột quỵ)"}
        </Fact>
        {type && <Fact label="Loại">{strokeTypeLabels[type]}</Fact>}
        {side && <Fact label="Bên bị ảnh hưởng">{sideLabels[side]}</Fact>}
        <Fact label="Bác sĩ">
          {titled(diagnosis.recorded_by.full_name, "doctor")},{" "}
          {formatMoment(diagnosis.recorded_at)}
        </Fact>
      </dl>
    </Group>
  )
}

function ScoreForm({
  orderId,
  save,
}: {
  orderId: string
  save: ReturnType<typeof useChange>
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [barthel, setBarthel] = useState("")
  const [fim, setFim] = useState("")

  return (
    <form
      aria-label="Chấm điểm lượng giá"
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        if (!checkFields(event.currentTarget.elements)) return
        save.mutate({
          method: "POST",
          path: `/api/therapy-orders/${orderId}/assessment`,
          body: {
            client_key: clientKey,
            barthel: Number(barthel),
            fim: fim ? Number(fim) : undefined,
          },
        })
      }}
    >
      <Group title="Điểm lượng giá">
        <div className="grid gap-4 px-3 py-2 sm:grid-cols-2">
          <Labelled
            label="Barthel, 0–100"
            htmlFor={`${id}-barthel`}
            hint="Mỗi mức cách nhau 5 điểm."
            error="Hãy nhập điểm Barthel từ 0 đến 100, chia hết cho 5."
          >
            <Input
              id={`${id}-barthel`}
              type="number"
              required
              min={0}
              max={100}
              step={5}
              value={barthel}
              onChange={(event) => setBarthel(event.target.value)}
            />
          </Labelled>
          <Labelled
            label="FIM, 18–126 (không bắt buộc)"
            htmlFor={`${id}-fim`}
            error="Hãy nhập điểm FIM từ 18 đến 126, hoặc để trống."
          >
            <Input
              id={`${id}-fim`}
              type="number"
              min={18}
              max={126}
              value={fim}
              onChange={(event) => setFim(event.target.value)}
            />
          </Labelled>
        </div>
      </Group>
      <div className="mt-4 space-y-4 px-3">
        <p className="text-sm text-muted-foreground">
          Lưu điểm sẽ hoàn tất chỉ định này. Điểm đã lưu không sửa được.
        </p>
        <FormError error={save.error} />
        <RequiredNote />
        <div className="flex justify-end">
          <Button type="submit" disabled={save.isPending}>
            Lưu điểm
          </Button>
        </div>
      </div>
    </form>
  )
}
