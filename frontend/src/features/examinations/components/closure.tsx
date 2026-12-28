import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Fact,
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  TextField,
  closeReasonLabels,
  errorMessage,
  formatBirthDate,
  formatMoment,
  useChange,
} from "@/features/home"
import type { CloseReason, Closure as ClosureData } from "@/features/home"
import type { Patient } from "@/features/patients"

import { examinationQueries } from "../api/examinations"

type Episode = Patient["episodes"][number]

/** What happens after the doctor asks, for the reasons that don't end it at once. */
const waits: Partial<Record<CloseReason, string>> = {
  patient_stopped:
    "Without their signature, the bookings stop now and the department head decides after the waiting time.",
  lost_contact:
    "The reception has to have phoned them on several days. The bookings stop now, and the department head decides after the waiting time.",
  doctor_stopped:
    "The department head approves it first. Then the patient gets notice, and you end it here afterwards.",
}

/** What stands in the way of the treatment now. */
export function TreatmentState({
  episode,
  isMain,
}: {
  episode: Episode
  isMain: boolean
}) {
  const closure = useQuery({
    ...examinationQueries.closure(episode.id),
    enabled: episode.is_closing,
  })
  const goOn = useChange({ success: "The treatment goes on." })
  const open = episode.is_closing ? closure.data : null
  if (!episode.hospitalized_at && !open) return null

  return (
    <div className="mt-4">
      {episode.hospitalized_at && (
        <GroupNote isAlert>
          In hospital since {formatMoment(episode.hospitalized_at)}. The
          treatment goes on once the main doctor has examined them and finds it
          safe.
        </GroupNote>
      )}
      {open && (
        <GroupNote
          isAlert
          action={
            isMain && (
              <Button
                variant="outline"
                size="sm"
                disabled={goOn.isPending}
                onClick={() =>
                  goOn.mutate({
                    method: "DELETE",
                    path: `/api/episodes/${episode.id}/closure`,
                  })
                }
              >
                Go on treating
              </Button>
            )
          }
        >
          About to end: {closeReasonLabels[open.reason]}. {nextStep(open)}
        </GroupNote>
      )}
      {goOn.isError && (
        <GroupNote isAlert>{errorMessage(goOn.error)}</GroupNote>
      )}
    </div>
  )
}

function nextStep({ status, due_on, is_due }: ClosureData) {
  const day = due_on && formatBirthDate(due_on)
  if (status === "approved") {
    return is_due
      ? "The notice is over, so the main doctor can end it."
      : `Approved. The main doctor can end it from ${day}.`
  }
  return is_due
    ? "The department head decides now."
    : `The department head can decide from ${day}.`
}

/** What only the main doctor does: end the treatment, or stop it for a hospital stay. */
export function EndTreatment({
  episode,
  onEnded,
}: {
  episode: Episode
  onEnded: () => Promise<void>
}) {
  const [step, setStep] = useState<"end" | "hospital" | null>(null)
  const close = () => setStep(null)
  const stay = useChange({
    success: "The treatment is stopped.",
    onDone: close,
  })

  return (
    <div className="mt-8 flex gap-1">
      {!episode.hospitalized_at && (
        <Button variant="ghost" size="sm" onClick={() => setStep("hospital")}>
          They are in hospital
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        className="text-destructive"
        onClick={() => setStep("end")}
      >
        End the treatment
      </Button>
      {step === "end" && (
        <CloseDialog episodeId={episode.id} onClose={close} onEnded={onEnded} />
      )}
      <AlertDialog
        open={step === "hospital"}
        onOpenChange={(isOpen) => !isOpen && close()}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Are they in hospital?</AlertDialogTitle>
            <AlertDialogDescription>
              This cancels every booking that is left. Nobody trains them until
              you have examined them again.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <FormError error={stay.error} />
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <Button
              disabled={stay.isPending}
              onClick={() =>
                stay.mutate({
                  method: "PUT",
                  path: `/api/episodes/${episode.id}/hospital-stay`,
                })
              }
            >
              Stop the treatment
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function CloseDialog({
  episodeId,
  onClose,
  onEnded,
}: {
  episodeId: string
  onClose: () => void
  onEnded: () => Promise<void>
}) {
  const id = useId()
  const [reason, setReason] = useState<CloseReason>("completed")
  const [summary, setSummary] = useState("")
  const [isSigned, setIsSigned] = useState(false)
  const save = useChange<{ closure: ClosureData }>({
    success: "Saved.",
    onDone: ({ closure }) =>
      // After any other end the record is closed to this doctor too.
      closure.status === "closed" && closure.reason !== "condition_changed"
        ? onEnded()
        : onClose(),
  })
  const isWaiting =
    reason in waits && !(reason === "patient_stopped" && isSigned)

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">End the treatment</DialogTitle>
          <DialogDescription>
            {isWaiting
              ? waits[reason]
              : reason === "condition_changed"
                ? "This cancels every booking that is left, and starts a new treatment with you."
                : "This cancels every booking that is left. You and the therapists can't open the record afterwards."}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({
              method: "PUT",
              path: `/api/episodes/${episodeId}/closure`,
              body: {
                reason,
                summary: summary.trim(),
                is_commitment_signed: reason === "patient_stopped" && isSigned,
              },
            })
          }}
        >
          <Labelled label="Reason" htmlFor={`${id}-reason`}>
            <NativeSelect
              id={`${id}-reason`}
              className="w-full"
              value={reason}
              onChange={(event) => setReason(event.target.value as CloseReason)}
            >
              {Object.entries(closeReasonLabels).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          {reason === "patient_stopped" && (
            <label className="flex cursor-pointer items-center gap-3 text-sm">
              <Checkbox checked={isSigned} onCheckedChange={setIsSigned} />
              They signed that they stop against advice
            </label>
          )}
          <TextField
            label="Summary"
            hint="What they reached, and what they do next."
            value={summary}
            onChange={setSummary}
          />
          <FormError error={save.error} />
          <DialogFooter>
            <Button
              type="submit"
              variant="destructive"
              disabled={save.isPending || !summary.trim()}
            >
              {isWaiting ? "Ask to end it" : "End the treatment"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** How an earlier treatment ended. */
export function Closure({ episodeId }: { episodeId: string }) {
  const closure = useQuery(examinationQueries.closure(episodeId))
  return (
    <Group title="Ended treatment">
      <Loaded query={closure}>
        {(ended) =>
          ended && (
            <dl className="grid gap-x-6 gap-y-3 px-3 py-2 text-sm sm:grid-cols-3">
              <Fact label="Ended">
                {ended.closed_at && formatMoment(ended.closed_at)}
              </Fact>
              <Fact label="Reason">{closeReasonLabels[ended.reason]}</Fact>
              <Fact label="By">{ended.requested_by.full_name}</Fact>
              <div className="sm:col-span-3">
                <Fact label="Summary">{ended.summary}</Fact>
              </div>
            </dl>
          )
        }
      </Loaded>
    </Group>
  )
}
