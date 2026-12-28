import { useId, useState } from "react"
import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  Choice,
  FormError,
  Labelled,
  TextField,
  homeKeys,
  retry,
  skillLabels,
  useChange,
} from "@/features/home"
import { apiFetch } from "@/features/auth"

import { useUploadConsent } from "../api/training"
import type { RoadmapItem } from "../api/training"

type Skill = keyof typeof skillLabels

function FormDialog({
  title,
  description,
  submit,
  error,
  isDisabled,
  onSubmit,
  onClose,
  children,
}: {
  title: string
  description: string
  submit: string
  error: unknown
  isDisabled: boolean
  onSubmit: () => void
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            onSubmit()
          }}
        >
          {children}
          <FormError error={error} />
          <DialogFooter>
            <Button type="submit" disabled={isDisabled}>
              {submit}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** Pausing needs a reason, and so does keeping a roadmap after a change. */
export function ReasonDialog({
  title,
  description,
  submit,
  path,
  onClose,
}: {
  title: string
  description: string
  submit: string
  path: string
  onClose: () => void
}) {
  const [reason, setReason] = useState("")
  const save = useChange({ success: "Saved.", onDone: onClose })
  return (
    <FormDialog
      title={title}
      description={description}
      submit={submit}
      error={save.error}
      isDisabled={save.isPending || !reason.trim()}
      onSubmit={() =>
        save.mutate({ method: "PUT", path, body: { reason: reason.trim() } })
      }
      onClose={onClose}
    >
      <TextField label="Reason" value={reason} onChange={setReason} />
    </FormDialog>
  )
}

/** The main doctor explained the roadmap, and whoever decides signed a paper. */
export function ConsentDialog({
  roadmapId,
  doctorId,
  onClose,
}: {
  roadmapId: string
  doctorId: number
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [decision, setDecision] = useState<"agreed" | "refused">("agreed")
  const [file, setFile] = useState<File | null>(null)
  const upload = useUploadConsent()
  const save = useChange({
    success: "Their decision is saved.",
    onDone: onClose,
  })

  return (
    <FormDialog
      title="Treatment consent"
      description="Explain the roadmap first. Then attach a photo or scan of the signed paper."
      submit="Save"
      error={upload.error ?? save.error}
      isDisabled={upload.isPending || save.isPending || !file}
      onSubmit={() => {
        if (!file) return
        upload.mutate(file, {
          onSuccess: (fileId) =>
            save.mutate({
              method: "POST",
              path: `/api/roadmap-versions/${roadmapId}/treatment-consents`,
              body: {
                client_key: clientKey,
                explained_by_id: doctorId,
                decision,
                method: "paper",
                evidence_file_id: fileId,
              },
            }),
        })
      }}
      onClose={onClose}
    >
      <Choice
        label="Their decision"
        options={{ agreed: "Agrees", refused: "Refuses" }}
        value={decision}
        onChange={setDecision}
      />
      <Labelled
        label="Signed paper"
        htmlFor={`${id}-file`}
        hint="PDF, JPEG or PNG, up to 10 MB."
      >
        <Input
          id={`${id}-file`}
          type="file"
          accept="application/pdf,image/jpeg,image/png"
          onChange={(event) => setFile(event.target.files?.[0] ?? null)}
        />
      </Labelled>
    </FormDialog>
  )
}

export function OrderDialog({
  episodeId,
  hasRoadmap,
  onClose,
}: {
  episodeId: string
  hasRoadmap: boolean
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [kind, setKind] = useState<"therapy" | "assessment">(
    hasRoadmap ? "therapy" : "assessment"
  )
  const [skill, setSkill] = useState<Skill>("physical")
  const [count, setCount] = useState("10")
  const save = useChange({ success: "Ordered.", onDone: onClose })

  return (
    <FormDialog
      title="Order therapy"
      description={
        hasRoadmap
          ? "Somebody then assigns a therapist and books the sessions."
          : "Without an approved roadmap a therapist can only assess them."
      }
      submit="Order"
      error={save.error}
      isDisabled={save.isPending}
      onSubmit={() =>
        save.mutate({
          method: "POST",
          path: `/api/episodes/${episodeId}/therapy-orders`,
          body: {
            client_key: clientKey,
            kind,
            skill,
            session_count: Number(count),
          },
        })
      }
      onClose={onClose}
    >
      {hasRoadmap && (
        <Choice
          label="Kind"
          options={{ therapy: "Therapy", assessment: "Assessment" }}
          value={kind}
          onChange={setKind}
        />
      )}
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Therapist" htmlFor={`${id}-skill`}>
          <NativeSelect
            id={`${id}-skill`}
            className="w-full"
            value={skill}
            onChange={(event) => setSkill(event.target.value as Skill)}
          >
            {(Object.entries(skillLabels) as Array<[Skill, string]>).map(
              ([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              )
            )}
          </NativeSelect>
        </Labelled>
        <Labelled label="Sessions" htmlFor={`${id}-count`}>
          <Input
            id={`${id}-count`}
            type="number"
            required
            min={1}
            max={100}
            value={count}
            onChange={(event) => setCount(event.target.value)}
          />
        </Labelled>
      </div>
    </FormDialog>
  )
}

const actions = {
  reduce_dose: "Reduce the dose of",
  change: "Change",
  remove: "Remove",
  add: "Add",
}

/** A therapist asks the main doctor for one change of the roadmap. */
export function ProposalDialog({
  episodeId,
  items,
  onClose,
}: {
  episodeId: string
  items: Array<RoadmapItem>
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [action, setAction] = useState<keyof typeof actions>("reduce_dose")
  const [picked, setPicked] = useState("")
  const [note, setNote] = useState("")
  const [reason, setReason] = useState("")
  const save = useChange({
    success: "The main doctor decides now.",
    onDone: onClose,
  })
  const catalogue = useQuery({
    retry,
    // The clinic page reads the same list.
    queryKey: [...homeKeys.all, "exercises", "rules"],
    queryFn: async () =>
      (
        await apiFetch<{
          exercises: Array<{ id: string; name: string; is_active: boolean }>
        }>("/api/exercises")
      ).exercises,
  })
  const current = items.map((it) => ({ id: it.technique_id, name: it.name }))
  const choices =
    action === "add"
      ? (catalogue.data ?? []).filter(
          (it) => it.is_active && current.every((old) => old.id !== it.id)
        )
      : current
  const exercise = choices.some((it) => it.id === picked) ? picked : ""

  return (
    <FormDialog
      title="Propose a change"
      description="Nothing changes until the main doctor accepts it."
      submit="Send"
      error={save.error ?? catalogue.error}
      isDisabled={save.isPending || !exercise || !reason.trim()}
      onSubmit={() =>
        save.mutate({
          method: "POST",
          path: `/api/episodes/${episodeId}/proposals`,
          body: {
            client_key: clientKey,
            kind: "roadmap_change",
            changes: [
              {
                action,
                technique_id: exercise,
                note: note.trim() || undefined,
              },
            ],
            reason: reason.trim(),
          },
        })
      }
      onClose={onClose}
    >
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Change" htmlFor={`${id}-action`}>
          <NativeSelect
            id={`${id}-action`}
            className="w-full"
            value={action}
            onChange={(event) =>
              setAction(event.target.value as keyof typeof actions)
            }
          >
            {Object.entries(actions).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {label}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled label="Exercise" htmlFor={`${id}-exercise`}>
          <NativeSelect
            id={`${id}-exercise`}
            className="w-full"
            value={exercise}
            onChange={(event) => setPicked(event.target.value)}
          >
            <NativeSelectOption value="">Choose…</NativeSelectOption>
            {choices.map((it) => (
              <NativeSelectOption key={it.id} value={it.id}>
                {it.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      </div>
      <TextField label="Details (optional)" value={note} onChange={setNote} />
      <TextField label="Why" value={reason} onChange={setReason} />
    </FormDialog>
  )
}
