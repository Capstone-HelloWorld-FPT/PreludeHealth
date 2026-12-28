import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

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
  const resume = useChange({ success: "The roadmap runs again." })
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
              roadmap ? `Roadmap, version ${roadmap.version_no}` : "Roadmap"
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
                      {roadmap ? "New version" : "Draft a roadmap"}
                    </Button>
                  )}
                  {decides && roadmap && !roadmap.paused_at && (
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => setStep("pause")}
                    >
                      Pause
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
                        Propose a change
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
                          Change
                        </Button>
                        <Button size="sm" onClick={() => setStep("approve")}>
                          Approve
                        </Button>
                      </span>
                    }
                  >
                    Version {draft.version_no} is a draft with{" "}
                    {draft.items.length} exercises.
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
                  !draft && <GroupNote>No roadmap yet.</GroupNote>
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
              title="Pause the roadmap"
              description="Nobody trains them until you resume it."
              submit="Pause"
              path={`/api/roadmap-versions/${roadmap.id}/pause`}
              onClose={close}
            />
          )}
          {step === "review" && roadmap && (
            <ReasonDialog
              title="Keep this roadmap"
              description="Their condition changed since you approved it."
              submit="Keep it"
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
                Resume
              </Button>
            )
          }
        >
          Paused{roadmap.pause_reason && `: ${roadmap.pause_reason}`}
        </GroupNote>
      )}
      {!isAgreed && (
        <GroupNote
          isAlert
          action={
            recordsConsent && (
              <Button size="sm" onClick={() => onStep("consent")}>
                Record consent
              </Button>
            )
          }
        >
          They haven&apos;t agreed to it yet, so nobody trains them.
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
                Keep it
              </Button>
            )
          }
        >
          Their condition changed. The main doctor has to look at it again.
        </GroupNote>
      )}
      {roadmap.items.map((item) => (
        <ExerciseRow key={item.id} item={item} />
      ))}
    </>
  )
}

const orderStatus = {
  waiting: "Waits for a therapist",
  assigned: "",
  completed: "Completed",
  cancelled: "Cancelled",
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
      title="Therapy"
      count={orders.data?.length}
      actions={
        onOrder && (
          <Button variant="outline" size="sm" onClick={onOrder}>
            Order therapy
          </Button>
        )
      }
    >
      <Loaded query={orders}>
        {(list) =>
          list.length === 0 ? (
            <GroupNote>Nothing ordered yet.</GroupNote>
          ) : (
            <ul>
              {list.map((order) => (
                <li
                  key={order.id}
                  className="flex min-h-11 flex-wrap items-center gap-x-3 px-3 py-1.5 text-sm"
                >
                  <span className="font-medium">
                    {skillLabels[order.skill]}
                    {order.kind === "assessment" && " assessment"}
                  </span>
                  <span className="text-muted-foreground">
                    {[
                      order.therapist?.full_name,
                      order.session_count && `${order.session_count} sessions`,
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
      title="Last 30 days"
      count={results.data?.length}
      actions={
        results.data &&
        results.data.length > 5 && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setShowsAll(!showsAll)}
          >
            {showsAll ? "Show fewer" : "Show all"}
          </Button>
        )
      }
    >
      <Loaded query={results}>
        {(list) =>
          list.length === 0 ? (
            <GroupNote>No exercises done yet.</GroupNote>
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
                    {it.is_home ? "At home" : it.recorded_by.full_name}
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
