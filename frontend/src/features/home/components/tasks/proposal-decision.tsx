import { useId, useState } from "react"

import { Checkbox } from "@/components/ui/checkbox"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { useChange } from "../../api/home"
import { stageLabels } from "../../labels"
import type { ClinicalStage, Proposal } from "../../types"
import { Labelled } from "../labelled"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"
import { titled } from "../../titles"

const actionLabels: Record<Proposal["changes"][number]["action"], string> = {
  add: "Thêm",
  remove: "Bỏ",
  reduce_dose: "Giảm liều",
  change: "Đổi",
}

type Change = Proposal["changes"][number]

const keyOf = (change: Change) => `${change.technique_id}:${change.body_region}`

export function ProposalDecision({
  proposal,
  onDone,
}: {
  proposal: Proposal
  onDone: () => void
}) {
  const id = useId()
  const isStage = proposal.kind === "clinical_stage"
  const [reason, setReason] = useState("")
  const [stage, setStage] = useState(proposal.target_stage)
  const [chosen, setChosen] = useState(proposal.changes.map(keyOf))
  const accepted_changes = proposal.changes
    .filter((change) => chosen.includes(keyOf(change)))
    .map(({ technique_id, body_region }) => ({ technique_id, body_region }))
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })
  const isOtherStage = isStage && stage !== proposal.target_stage

  return (
    <>
      <dl className="space-y-3">
        <Fact
          label={`Lý do ${titled(proposal.sent_by.full_name, "therapist")} đề nghị`}
        >
          {proposal.reason}
        </Fact>
      </dl>
      {proposal.is_for_earlier_version && (
        <p className="font-medium">
          Lộ trình đã thay đổi kể từ khi đề nghị này được gửi.
        </p>
      )}

      {isStage ? (
        <Labelled
          label="Giai đoạn lâm sàng mới"
          htmlFor={id}
          hint={isOtherStage ? "Chọn giai đoạn khác cần ghi lý do." : undefined}
        >
          <NativeSelect
            id={id}
            className="w-full"
            value={stage ?? ""}
            onChange={(event) => setStage(event.target.value as ClinicalStage)}
          >
            {Object.entries(stageLabels).map(([value, label]) => (
              <NativeSelectOption key={value} value={value}>
                {label}
                {value === proposal.target_stage && " (đề nghị)"}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
      ) : (
        <fieldset className="space-y-3">
          <legend className="mb-2 text-xs text-muted-foreground">
            Chọn các thay đổi muốn chấp nhận. Chúng sẽ được đưa vào bản nháp
            mới; lộ trình đang dùng vẫn giữ nguyên cho đến khi bạn duyệt.
          </legend>
          {proposal.changes.map((change) => (
            <label
              key={keyOf(change)}
              className="flex cursor-pointer items-start gap-3"
            >
              <Checkbox
                className="mt-0.5"
                checked={chosen.includes(keyOf(change))}
                onCheckedChange={(isChecked) =>
                  setChosen(
                    isChecked
                      ? [...chosen, keyOf(change)]
                      : chosen.filter((it) => it !== keyOf(change))
                  )
                }
              />
              <span>
                {actionLabels[change.action]}{" "}
                <strong className="font-medium">{change.name}</strong>
                {change.note && (
                  <span className="block text-muted-foreground">
                    {change.note}
                  </span>
                )}
              </span>
            </label>
          ))}
        </fieldset>
      )}

      <TextField
        label="Lý do"
        hint="Bắt buộc khi từ chối."
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Chấp nhận"
        reason={reason}
        isPending={decide.isPending}
        cannotAccept={
          isStage ? isOtherStage && !reason.trim() : chosen.length === 0
        }
        onDecide={(accepted) =>
          decide.mutate({
            method: "PUT",
            path: `/api/proposals/${proposal.id}/decision`,
            body: {
              accepted,
              reason: reason.trim() || undefined,
              ...(accepted && isStage && { target_stage: stage }),
              ...(accepted && !isStage && { accepted_changes }),
            },
          })
        }
      />
    </>
  )
}
