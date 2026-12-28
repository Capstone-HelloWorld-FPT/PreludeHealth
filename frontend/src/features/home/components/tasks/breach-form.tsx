import { useId, useState } from "react"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"

import { useAccess, useChange } from "../../api/home"
import { formatMoment, toInstant } from "../../clinic-time"
import type { DataBreach } from "../../types"
import { Labelled } from "../labelled"
import { Fact, FormError, TextField } from "./parts"

type Step =
  "attack_reported_at" | "authority_notified_at" | "patients_notified_at"

/** Records what was done about a leak. Only what changed is sent. */
export function BreachForm({
  breach,
  onDone,
}: {
  breach: DataBreach
  onDone: () => void
}) {
  const { data: access } = useAccess()
  const id = useId()
  const [times, setTimes] = useState<Partial<Record<Step, string>>>({})
  const [affected, setAffected] = useState(`${breach.affected_count ?? ""}`)
  const [consequences, setConsequences] = useState(breach.consequences ?? "")
  const [actions, setActions] = useState(breach.actions_taken ?? "")
  const [level, setLevel] = useState(breach.breach_level ?? "")
  const [isResolved, setIsResolved] = useState(false)
  const save = useChange({ success: "Đã cập nhật vụ lộ dữ liệu.", onDone })

  const steps: Array<{ step: Step; label: string; due: string }> = [
    ...(breach.attack_due_at
      ? [
          {
            step: "attack_reported_at" as const,
            label: "Đã báo cáo tấn công",
            due: breach.attack_due_at,
          },
        ]
      : []),
    {
      step: "authority_notified_at",
      label: "Đã thông báo cơ quan chức năng",
      due: breach.authority_due_at,
    },
    {
      step: "patients_notified_at",
      label: "Đã thông báo người bệnh",
      due: breach.authority_due_at,
    },
  ]

  const changed: Record<string, unknown> = {}
  for (const [step, local] of Object.entries(times)) {
    if (local) changed[step] = toInstant(local)
  }
  if (affected !== `${breach.affected_count ?? ""}`) {
    changed.affected_count = affected === "" ? null : Number(affected)
  }
  const texts = [
    ["consequences", consequences, breach.consequences],
    ["actions_taken", actions, breach.actions_taken],
    ["breach_level", level, breach.breach_level],
  ] as const
  for (const [field, value, before] of texts) {
    if (value.trim() !== (before ?? "").trim())
      changed[field] = value.trim() || null
  }

  return (
    <>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Phát hiện lúc">{formatMoment(breach.detected_at)}</Fact>
        <Fact label="Người báo cáo">{breach.reported_by.full_name}</Fact>
        {steps
          .filter(({ step }) => breach[step])
          .map(({ step, label }) => (
            <Fact key={step} label={label}>
              {formatMoment(breach[step]!)}
            </Fact>
          ))}
      </dl>
      <div className="grid gap-4 sm:grid-cols-2">
        {steps
          .filter(({ step }) => !breach[step])
          .map(({ step, label, due }) => (
            <Labelled
              key={step}
              label={`Thời điểm: ${label.toLowerCase()}`}
              htmlFor={`${id}-${step}`}
              hint={`Hạn ${formatMoment(due)}`}
            >
              <Input
                id={`${id}-${step}`}
                type="datetime-local"
                value={times[step] ?? ""}
                onChange={(event) =>
                  setTimes({ ...times, [step]: event.target.value })
                }
              />
            </Labelled>
          ))}
        <Labelled label="Số người bị ảnh hưởng" htmlFor={`${id}-affected`}>
          <Input
            id={`${id}-affected`}
            type="number"
            min={0}
            value={affected}
            onChange={(event) => setAffected(event.target.value)}
          />
        </Labelled>
      </div>
      <TextField
        label="Hậu quả"
        value={consequences}
        onChange={setConsequences}
      />
      <TextField
        label="Biện pháp đã thực hiện"
        value={actions}
        onChange={setActions}
      />
      {access?.nodes.includes("data_breaches.conclude") ? (
        <TextField
          label="Kết luận: mức độ nghiêm trọng"
          value={level}
          onChange={setLevel}
        />
      ) : (
        breach.breach_level && (
          <dl>
            <Fact label="Kết luận">{breach.breach_level}</Fact>
          </dl>
        )
      )}
      <label className="flex cursor-pointer items-center gap-3">
        <Checkbox
          checked={isResolved}
          onCheckedChange={(isChecked) => setIsResolved(isChecked)}
        />
        Đã xử lý xong, gỡ khỏi danh sách.
      </label>
      <FormError error={save.error} />
      <DialogFooter>
        <Button
          disabled={
            save.isPending || (!isResolved && Object.keys(changed).length === 0)
          }
          onClick={() =>
            save.mutate({
              method: "PATCH",
              path: `/api/data-breaches/${breach.id}`,
              body: {
                ...changed,
                ...(isResolved && { resolved_at: new Date().toISOString() }),
              },
            })
          }
        >
          Lưu
        </Button>
      </DialogFooter>
    </>
  )
}
