import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { apiFetch } from "@/features/auth"
import {
  Labelled,
  TextField,
  homeKeys,
  limbLabels,
  retry,
  useChange,
} from "@/features/home"
import type { Limb } from "@/features/home"

import type { RoadmapItem } from "../api/training"
import { exerciseKey } from "./exercise-options"
import { FormDialog } from "./forms"

const actions = {
  reduce_dose: "Giảm liều",
  change: "Thay đổi",
  remove: "Bỏ",
  add: "Thêm",
}

type CatalogueExercise = {
  id: string
  name: string
  is_active: boolean
  body_regions: Array<Limb>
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
  const [limb, setLimb] = useState("")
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
        await apiFetch<{ exercises: Array<CatalogueExercise> }>(
          "/api/exercises"
        )
      ).exercises,
  })

  const isNew = action === "add"
  const taken = items.map(exerciseKey)
  const freeLimbsOf = (exercise: CatalogueExercise) =>
    exercise.body_regions.filter(
      (region) =>
        !taken.includes(
          exerciseKey({ technique_id: exercise.id, body_region: region })
        )
    )
  const addable = (catalogue.data ?? []).filter((exercise) => {
    const isByLimb = exercise.body_regions.length > 0
    const isThere = items.some((it) => it.technique_id === exercise.id)
    return (
      exercise.is_active &&
      (isByLimb ? freeLimbsOf(exercise).length > 0 : !isThere)
    )
  })
  const choices = isNew
    ? addable.map((it) => ({ value: it.id, name: it.name }))
    : items.map((it) => ({ value: exerciseKey(it), name: it.name }))

  const added = isNew ? addable.find((it) => it.id === picked) : undefined
  const changed = isNew
    ? undefined
    : items.find((it) => exerciseKey(it) === picked)
  const limbs = added ? freeLimbsOf(added) : []
  const chosenLimb = limbs.find((region) => region === limb)
  const techniqueId = added?.id ?? changed?.technique_id
  const bodyRegion = chosenLimb ?? changed?.body_region

  return (
    <FormDialog
      title="Đề nghị thay đổi lộ trình tập"
      description="Chưa có gì thay đổi cho đến khi bác sĩ chính chấp nhận."
      submit="Gửi bác sĩ chính"
      error={save.error ?? catalogue.error}
      isDisabled={save.isPending}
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
                technique_id: techniqueId,
                body_region: bodyRegion || undefined,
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
        <Labelled label="Muốn thay đổi gì" htmlFor={`${id}-action`}>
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
        <Labelled
          label="Bài tập"
          htmlFor={`${id}-exercise`}
          error="Hãy chọn bài tập."
        >
          <NativeSelect
            id={`${id}-exercise`}
            required
            className="w-full"
            value={techniqueId ? picked : ""}
            onChange={(event) => setPicked(event.target.value)}
          >
            <NativeSelectOption value="">Chọn…</NativeSelectOption>
            {choices.map((it) => (
              <NativeSelectOption key={it.value} value={it.value}>
                {it.name}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      </div>
      {limbs.length > 0 && (
        <Labelled label="Vùng tập" htmlFor={`${id}-limb`}>
          <NativeSelect
            id={`${id}-limb`}
            className="w-full"
            value={chosenLimb ?? ""}
            onChange={(event) => setLimb(event.target.value)}
          >
            <NativeSelectOption value="">Để bác sĩ chọn</NativeSelectOption>
            {limbs.map((region) => (
              <NativeSelectOption key={region} value={region}>
                {limbLabels[region]}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      )}
      <TextField
        label="Chi tiết (không bắt buộc)"
        value={note}
        onChange={setNote}
      />
      <TextField
        label="Lý do"
        required
        error="Hãy nhập lý do."
        value={reason}
        onChange={setReason}
      />
    </FormDialog>
  )
}
