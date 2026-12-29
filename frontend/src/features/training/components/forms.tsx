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

export function FormDialog({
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
  children?: ReactNode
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
  const save = useChange({ success: "Đã lưu.", onDone: onClose })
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
      <TextField label="Lý do" value={reason} onChange={setReason} />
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
    success: "Đã lưu quyết định.",
    onDone: onClose,
  })

  return (
    <FormDialog
      title="Đồng ý điều trị"
      description="Giải thích lộ trình trước, sau đó đính kèm ảnh hoặc bản quét giấy đã ký."
      submit="Lưu"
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
        label="Quyết định"
        options={{ agreed: "Đồng ý", refused: "Từ chối" }}
        value={decision}
        onChange={setDecision}
      />
      <Labelled
        label="Giấy đã ký"
        htmlFor={`${id}-file`}
        hint="PDF, JPEG hoặc PNG, tối đa 10 MB."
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
  startsWithAssessment,
  onClose,
}: {
  episodeId: string
  hasRoadmap: boolean
  startsWithAssessment: boolean
  onClose: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [kind, setKind] = useState<"therapy" | "assessment">(
    hasRoadmap && !startsWithAssessment ? "therapy" : "assessment"
  )
  const isTherapy = kind === "therapy"
  const [skill, setSkill] = useState<Skill>("physical")
  const [count, setCount] = useState("10")
  const save = useChange({ success: "Đã ra chỉ định.", onDone: onClose })

  return (
    <FormDialog
      title={isTherapy ? "Chỉ định tập" : "Chỉ định lượng giá"}
      description={
        isTherapy
          ? "Sau đó sẽ có người phân công kỹ thuật viên và đặt buổi tập."
          : hasRoadmap
            ? "Sau đó sẽ có người phân công kỹ thuật viên chấm điểm."
            : "Khi chưa có lộ trình được duyệt, kỹ thuật viên chỉ có thể lượng giá."
      }
      submit="Chỉ định"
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
            session_count: isTherapy ? Number(count) : undefined,
          },
        })
      }
      onClose={onClose}
    >
      {hasRoadmap && (
        <Choice
          label="Loại"
          options={{ therapy: "Tập trị liệu", assessment: "Lượng giá" }}
          value={kind}
          onChange={setKind}
        />
      )}
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Kỹ thuật viên" htmlFor={`${id}-skill`}>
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
        {isTherapy && (
          <Labelled label="Số buổi tập" htmlFor={`${id}-count`}>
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
        )}
      </div>
    </FormDialog>
  )
}

const actions = {
  reduce_dose: "Giảm liều",
  change: "Thay đổi",
  remove: "Bỏ",
  add: "Thêm",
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
    success: "Đã gửi đề nghị cho bác sĩ chính.",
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
      title="Đề nghị thay đổi"
      description="Chưa có gì thay đổi cho đến khi bác sĩ chính chấp nhận."
      submit="Gửi"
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
        <Labelled label="Thay đổi" htmlFor={`${id}-action`}>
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
        <Labelled label="Bài tập" htmlFor={`${id}-exercise`}>
          <NativeSelect
            id={`${id}-exercise`}
            className="w-full"
            value={exercise}
            onChange={(event) => setPicked(event.target.value)}
          >
            <NativeSelectOption value="">Chọn…</NativeSelectOption>
            {choices.map((it) => (
              <NativeSelectOption key={it.id} value={it.id}>
                {it.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      </div>
      <TextField
        label="Chi tiết (không bắt buộc)"
        value={note}
        onChange={setNote}
      />
      <TextField label="Lý do" value={reason} onChange={setReason} />
    </FormDialog>
  )
}
