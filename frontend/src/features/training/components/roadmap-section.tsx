import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ClipboardListIcon, DumbbellIcon, RouteIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  GroupNote,
  Loaded,
  ReportButton,
  TaskDialog,
  errorMessage,
  formatBirthDate,
  resultLabels,
  skillLabels,
  useChange,
} from "@/features/home"
import { patientQueries } from "@/features/patients"
import type { Patient } from "@/features/patients"

import { trainingQueries } from "../api/training"
import type { Roadmap } from "../api/training"
import { DraftForm } from "./draft-form"
import { ExerciseRow } from "./exercise-row"
import {
  ConsentDialog,
  OrderDialog,
  ProposalDialog,
  ReasonDialog,
} from "./forms"

type Step =
  "draft" | "approve" | "consent" | "pause" | "review" | "order" | "propose"

/** The exercises of one patient: what the doctor planned, who trains them, and how it goes. */
export function RoadmapSection({
  patient,
  episodeId,
  doctorId,
  accountId,
  nodes,
}: {
  patient: Patient
  episodeId: string
  doctorId?: number
  accountId: number
  nodes: Array<string>
}) {
  const isMain = doctorId === accountId
  const decides = isMain && nodes.includes("patients.roadmaps.approve")
  const recordsConsent =
    decides || nodes.includes("patients.treatment_consents.record")
  const orders = isMain && nodes.includes("patients.therapy_orders.manage")
  const [step, setStep] = useState<Step | null>(null)
  const current = useQuery(trainingQueries.current(episodeId))
  const versions = useQuery({
    ...trainingQueries.versions(episodeId),
    enabled: decides,
  })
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

  return (
    <Loaded query={current}>
      {({ roadmap, is_treatment_agreed: isAgreed }) => (
        <>
          <Group
            title={
              roadmap ? `Lộ trình, phiên bản ${roadmap.version_no}` : "Lộ trình"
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
                      onClick={() => setStep("pause")}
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
                        onClick={() => setStep("propose")}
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
                last={(draft ?? roadmap)?.items ?? []}
                onClose={close}
              />
            ) : (
              <>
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
                        <Button size="sm" onClick={() => setStep("approve")}>
                          Duyệt
                        </Button>
                      </span>
                    }
                  >
                    Phiên bản {draft.version_no} là bản nháp gồm{" "}
                    {draft.items.length} bài tập.
                  </GroupNote>
                )}
                {roadmap ? (
                  <Running
                    roadmap={roadmap}
                    isAgreed={isAgreed}
                    decides={decides}
                    recordsConsent={recordsConsent}
                    isResuming={resume.isPending}
                    onStep={setStep}
                    onResume={() =>
                      resume.mutate({
                        method: "DELETE",
                        path: `/api/roadmap-versions/${roadmap.id}/pause`,
                      })
                    }
                  />
                ) : (
                  !draft && (
                    <EmptyState icon={RouteIcon} title="Chưa có lộ trình" />
                  )
                )}
                {resume.isError && (
                  <GroupNote isAlert>{errorMessage(resume.error)}</GroupNote>
                )}
              </>
            )}
          </Group>
          <Orders
            episodeId={episodeId}
            onOrder={orders ? () => setStep("order") : undefined}
          />
          <Results episodeId={episodeId} />

          {step === "approve" && draft && (
            <TaskDialog
              task={{
                kind: "draft",
                id: draft.id,
                since: draft.created_at,
                item: { ...draft, patient },
              }}
              onClose={close}
            />
          )}
          {step === "consent" && roadmap && doctorId && (
            <ConsentDialog
              roadmapId={roadmap.id}
              doctorId={doctorId}
              onClose={close}
            />
          )}
          {step === "pause" && roadmap && (
            <ReasonDialog
              title="Tạm dừng lộ trình"
              description="Sẽ không ai cho tập cho đến khi bạn tiếp tục."
              submit="Tạm dừng"
              path={`/api/roadmap-versions/${roadmap.id}/pause`}
              onClose={close}
            />
          )}
          {step === "review" && roadmap && (
            <ReasonDialog
              title="Giữ lộ trình này"
              description="Tình trạng người bệnh đã thay đổi từ khi bạn duyệt."
              submit="Giữ lại"
              path={`/api/roadmap-versions/${roadmap.id}/review`}
              onClose={close}
            />
          )}
          {step === "order" && (
            <OrderDialog
              episodeId={episodeId}
              hasRoadmap={roadmap !== null}
              onClose={close}
            />
          )}
          {step === "propose" && roadmap && (
            <ProposalDialog
              episodeId={episodeId}
              items={roadmap.items}
              onClose={close}
            />
          )}
        </>
      )}
    </Loaded>
  )
}

function Running({
  roadmap,
  isAgreed,
  decides,
  recordsConsent,
  isResuming,
  onStep,
  onResume,
}: {
  roadmap: Roadmap
  isAgreed: boolean
  decides: boolean
  recordsConsent: boolean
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

const orderStatus = {
  waiting: "Chờ kỹ thuật viên",
  assigned: "",
  completed: "Hoàn thành",
  cancelled: "Đã hủy",
}

function Orders({
  episodeId,
  onOrder,
}: {
  episodeId: string
  onOrder?: () => void
}) {
  const orders = useQuery(patientQueries.orders(episodeId))
  // Whoever only looks may not list orders.
  if (orders.isError && !onOrder) return null
  return (
    <Group
      title="Chỉ định tập"
      count={orders.data?.length}
      actions={
        onOrder && (
          <Button variant="outline" size="sm" onClick={onOrder}>
            Chỉ định tập
          </Button>
        )
      }
    >
      <Loaded query={orders}>
        {(list) =>
          list.length === 0 ? (
            <EmptyState icon={ClipboardListIcon} title="Chưa có chỉ định nào" />
          ) : (
            <ul>
              {list.map((order) => (
                <li
                  key={order.id}
                  className="flex min-h-11 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="font-medium">
                    {skillLabels[order.skill]}
                    {order.kind === "assessment" && " (lượng giá)"}
                  </span>
                  <span className="text-muted-foreground">
                    {[
                      order.therapist?.full_name,
                      order.session_count && `${order.session_count} buổi tập`,
                      orderStatus[order.status],
                    ]
                      .filter(Boolean)
                      .join(" · ")}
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
            <EmptyState
              icon={DumbbellIcon}
              title="Chưa có bài tập nào được ghi nhận"
            />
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
                    {it.is_home ? "Tại nhà" : it.recorded_by.full_name}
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
