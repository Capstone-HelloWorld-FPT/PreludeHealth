import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  DroppedSuggestions,
  Group,
  GroupNote,
  Loaded,
  ReportButton,
  TaskDialog,
  errorMessage,
  formatBirthDate,
  formatMoment,
  resultLabels,
  useChange,
  titled,
} from "@/features/home"
import type { DecisionMaker, Patient } from "@/features/patients"

import { trainingQueries } from "../api/training"
import type { ClinicRefusal, Roadmap } from "../api/training"
import { DraftForm } from "./draft-form"
import { ProposalDialog } from "./proposal-dialog"
import { ExerciseRow } from "./exercise-row"
import { ConsentDialog, OrderDialog, ReasonDialog } from "./forms"
import { Orders } from "./orders"
import { Reports } from "./reports"
import { Scores } from "./scores"

type Step =
  | "draft"
  | "approve"
  | "consent"
  | "clinic_consent"
  | "pause"
  | "review"
  | "order"
  | "assess"
  | "propose"

/** The exercises of one patient: what the doctor planned, who trains them, and how it goes. */
export function RoadmapSection({
  patient,
  episodeId,
  doctorId,
  accountId,
  nodes,
  ordersAssessment = false,
  onExamine,
}: {
  patient: Patient
  episodeId: string
  doctorId?: number
  accountId: number
  nodes: Array<string>
  /** Opens the form for an assessment order at once. */
  ordersAssessment?: boolean
  onExamine?: () => void
}) {
  const navigate = useNavigate()
  const isMain = doctorId === accountId
  const decides = isMain && nodes.includes("patients.roadmaps.approve")
  const recordsConsent =
    decides || nodes.includes("patients.treatment_consents.record")
  const orders = isMain && nodes.includes("patients.therapy_orders.manage")
  const decidesForClinic = nodes.includes("patients.treatment_consents.decide")
  const [step, setStep] = useState<Step | null>(
    ordersAssessment ? "assess" : null
  )
  const current = useQuery(trainingQueries.current(episodeId))
  const versions = useQuery({
    ...trainingQueries.versions(episodeId),
    enabled: decides,
  })
  const [shown, setShown] = useState<{
    roadmap: Roadmap | null
    draft?: Roadmap
  }>()
  const resume = useChange({ success: "Đã tiếp tục lộ trình." })
  const close = () => setStep(null)

  // The draft form starts from the draft, so both must be known.
  if (decides && !versions.data) {
    return (
      <div className="mt-8">
        <Loaded query={versions}>{() => null}</Loaded>
      </div>
    )
  }
  const draft = versions.data?.find((it) => it.status === "draft")
  const newest = versions.data?.[0]

  return (
    <Loaded query={current}>
      {({
        roadmap,
        is_treatment_agreed: isAgreed,
        clinic_refusal: refusal,
      }) => {
        const show = (next: Step) => {
          setShown({ roadmap, draft })
          setStep(next)
        }
        return (
          <>
            <Group
              title={
                roadmap
                  ? `Lộ trình, phiên bản ${roadmap.version_no}`
                  : "Lộ trình"
              }
              actions={
                step !== "draft" && (
                  <>
                    {decides && !draft && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setStep("draft")}
                      >
                        {roadmap ? "Phiên bản mới" : "Soạn lộ trình"}
                      </Button>
                    )}
                    {decides && roadmap && !roadmap.paused_at && (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => show("pause")}
                      >
                        Tạm dừng
                      </Button>
                    )}
                    {roadmap &&
                      !isMain &&
                      nodes.includes("patients.proposals.send") && (
                        <Button
                          variant="outline"
                          size="sm"
                          onClick={() => show("propose")}
                        >
                          Đề nghị thay đổi
                        </Button>
                      )}
                    {(decides ||
                      nodes.includes("patients.therapy_sessions.record")) && (
                      <ReportButton episodeId={episodeId} />
                    )}
                  </>
                )
              }
            >
              {step === "draft" ? (
                <DraftForm
                  episodeId={episodeId}
                  draftId={draft?.id}
                  name={draft?.name}
                  last={(draft ?? roadmap)?.items ?? []}
                  onClose={close}
                  onExamine={onExamine}
                  onAssess={orders ? () => setStep("assess") : undefined}
                  onOpenTasks={() => void navigate({ to: "/home" })}
                />
              ) : (
                <>
                  {roadmap?.name && (
                    <p className="px-3 py-1.5 text-sm break-all text-muted-foreground">
                      Tên phiên bản: {roadmap.name}
                    </p>
                  )}
                  {draft && (
                    <GroupNote
                      action={
                        <span className="flex gap-1">
                          <Button
                            variant="ghost"
                            size="sm"
                            onClick={() => setStep("draft")}
                          >
                            Sửa
                          </Button>
                          <Button size="sm" onClick={() => show("approve")}>
                            Duyệt
                          </Button>
                        </span>
                      }
                    >
                      Phiên bản {draft.version_no}
                      {draft.name && (
                        <span className="break-all"> ({draft.name})</span>
                      )}{" "}
                      là bản nháp gồm {draft.items.length} bài tập.
                    </GroupNote>
                  )}
                  {!draft && newest?.status === "outdated" && (
                    <GroupNote>
                      Bản nháp phiên bản {newest.version_no} đã hết hiệu lực
                      {newest.has_newer_examination && " vì có lần khám mới"}.
                      Hãy soạn bản nháp mới.
                    </GroupNote>
                  )}
                  <DroppedSuggestions list={draft?.dropped_suggestions} />
                  {roadmap ? (
                    <Running
                      roadmap={roadmap}
                      isAgreed={isAgreed}
                      refusal={refusal}
                      decides={decides}
                      recordsConsent={recordsConsent}
                      decidesForClinic={decidesForClinic}
                      deciderKind={patient.decision_maker?.kind}
                      isResuming={resume.isPending}
                      onStep={show}
                      onResume={() =>
                        resume.mutate({
                          method: "DELETE",
                          path: `/api/roadmap-versions/${roadmap.id}/pause`,
                        })
                      }
                    />
                  ) : (
                    !draft && <EmptyState title="Chưa có lộ trình" />
                  )}
                  {resume.isError && (
                    <GroupNote isAlert>{errorMessage(resume.error)}</GroupNote>
                  )}
                </>
              )}
            </Group>
            <Orders
              episodeId={episodeId}
              mayScore={isMain && nodes.includes("patients.visits.manage")}
              onAssess={orders ? () => setStep("assess") : undefined}
              onTrain={orders && roadmap ? () => setStep("order") : undefined}
            />
            <Scores
              episodeId={episodeId}
              onAssess={orders ? () => setStep("assess") : undefined}
              isTherapist={
                !isMain && nodes.includes("patients.therapy_sessions.record")
              }
            />
            <Results episodeId={episodeId} />
            <Reports episodeId={episodeId} />

            {step === "approve" && shown?.draft && (
              <TaskDialog
                task={{
                  kind: "draft",
                  id: shown.draft.id,
                  since: shown.draft.created_at,
                  item: { ...shown.draft, patient },
                }}
                onClose={close}
              />
            )}
            {step === "consent" && shown?.roadmap && doctorId && (
              <ConsentDialog
                roadmapId={shown.roadmap.id}
                doctorId={doctorId}
                onClose={close}
              />
            )}
            {step === "clinic_consent" && shown?.roadmap && (
              <TaskDialog
                task={{
                  kind: "clinic_consent",
                  id: shown.roadmap.id,
                  since: shown.roadmap.created_at,
                  item: {
                    roadmap_version_id: shown.roadmap.id,
                    version_no: shown.roadmap.version_no,
                    name: shown.roadmap.name,
                    patient,
                  },
                }}
                onClose={close}
              />
            )}
            {step === "pause" && shown?.roadmap && (
              <ReasonDialog
                title="Tạm dừng lộ trình"
                description="Sẽ không ai cho tập cho đến khi bạn tiếp tục."
                submit="Tạm dừng"
                path={`/api/roadmap-versions/${shown.roadmap.id}/pause`}
                onClose={close}
              />
            )}
            {step === "review" && shown?.roadmap && (
              <ReasonDialog
                title="Giữ lộ trình này"
                description="Tình trạng người bệnh đã thay đổi từ khi bạn duyệt."
                submit="Giữ lại"
                path={`/api/roadmap-versions/${shown.roadmap.id}/review`}
                onClose={close}
              />
            )}
            {(step === "order" || step === "assess") && (
              <OrderDialog
                episodeId={episodeId}
                kind={step === "order" ? "therapy" : "assessment"}
                hasRoadmap={roadmap !== null}
                onClose={close}
              />
            )}
            {step === "propose" && shown?.roadmap && (
              <ProposalDialog
                episodeId={episodeId}
                items={shown.roadmap.items}
                onClose={close}
              />
            )}
          </>
        )
      }}
    </Loaded>
  )
}

function Running({
  roadmap,
  isAgreed,
  refusal,
  decides,
  recordsConsent,
  decidesForClinic,
  deciderKind,
  isResuming,
  onStep,
  onResume,
}: {
  roadmap: Roadmap
  isAgreed: boolean
  refusal?: ClinicRefusal
  decides: boolean
  recordsConsent: boolean
  decidesForClinic: boolean
  deciderKind?: DecisionMaker["kind"]
  isResuming: boolean
  onStep: (step: Step) => void
  onResume: () => void
}) {
  return (
    <>
      {roadmap.paused_at && (
        <GroupNote
          isAlert
          action={
            decides && (
              <Button
                variant="outline"
                size="sm"
                disabled={isResuming}
                onClick={onResume}
              >
                Tiếp tục
              </Button>
            )
          }
        >
          Đã tạm dừng{roadmap.pause_reason && `: ${roadmap.pause_reason}`}
        </GroupNote>
      )}
      {!isAgreed && (
        <MissingConsentNote
          deciderKind={deciderKind}
          refusal={refusal}
          recordsConsent={recordsConsent}
          decidesForClinic={decidesForClinic}
          onStep={onStep}
        />
      )}
      {roadmap.needs_review_at && (
        <GroupNote
          isAlert
          action={
            decides && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => onStep("review")}
              >
                Giữ lại
              </Button>
            )
          }
        >
          Tình trạng đã thay đổi. Bác sĩ chính cần xem lại.
        </GroupNote>
      )}
      {roadmap.items.map((item) => (
        <ExerciseRow key={item.id} item={item} />
      ))}
    </>
  )
}

function MissingConsentNote({
  deciderKind,
  refusal,
  recordsConsent,
  decidesForClinic,
  onStep,
}: {
  deciderKind?: DecisionMaker["kind"]
  refusal?: ClinicRefusal
  recordsConsent: boolean
  decidesForClinic: boolean
  onStep: (step: Step) => void
}) {
  if (deciderKind === "nobody") {
    return (
      <GroupNote isAlert>
        Chưa đồng ý điều trị. Bác sĩ cần đánh giá khả năng tự quyết của người
        bệnh trước.
      </GroupNote>
    )
  }
  if (deciderKind === "clinic") {
    return (
      <GroupNote
        isAlert
        action={
          decidesForClinic && (
            <Button size="sm" onClick={() => onStep("clinic_consent")}>
              Quyết định
            </Button>
          )
        }
      >
        {refusal ? (
          <span className="block whitespace-pre-wrap">
            Trưởng khoa đã{" "}
            {refusal.decision === "withdrawn"
              ? "rút lại đồng ý điều trị"
              : "từ chối điều trị"}{" "}
            lúc {formatMoment(refusal.decided_at)}.
            {refusal.reason && `\nLý do: ${refusal.reason}`}
          </span>
        ) : (
          "Chưa đồng ý điều trị. Không có ai quyết thay người bệnh, nên Trưởng khoa sẽ là người quyết định."
        )}
      </GroupNote>
    )
  }
  return (
    <GroupNote
      isAlert
      action={
        recordsConsent && (
          <Button size="sm" onClick={() => onStep("consent")}>
            Ghi nhận đồng ý
          </Button>
        )
      }
    >
      Chưa đồng ý điều trị nên chưa thể bắt đầu tập.
    </GroupNote>
  )
}

function Results({ episodeId }: { episodeId: string }) {
  const results = useQuery(trainingQueries.results(episodeId))
  const [showsAll, setShowsAll] = useState(false)
  return (
    <Group
      title="30 ngày qua"
      count={results.data?.length}
      actions={
        results.data &&
        results.data.length > 5 && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setShowsAll(!showsAll)}
          >
            {showsAll ? "Thu gọn" : "Xem tất cả"}
          </Button>
        )
      }
    >
      <Loaded query={results}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState title="Chưa có bài tập nào được ghi nhận" />
          ) : (
            <ul>
              {(showsAll ? list : list.slice(0, 5)).map((it) => (
                <li
                  key={it.id}
                  className="flex min-h-9 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="w-20 text-muted-foreground tabular-nums">
                    {formatBirthDate(it.done_on)}
                  </span>
                  <span className="font-medium">{it.name}</span>
                  <span className="text-muted-foreground">
                    {[resultLabels[it.result], it.reason]
                      .filter(Boolean)
                      .join(": ")}
                  </span>
                  <span className="ml-auto text-muted-foreground">
                    {it.is_home
                      ? "Tại nhà"
                      : titled(it.recorded_by.full_name, "therapist")}
                  </span>
                </li>
              ))}
            </ul>
          )
        }
      </Loaded>
    </Group>
  )
}
