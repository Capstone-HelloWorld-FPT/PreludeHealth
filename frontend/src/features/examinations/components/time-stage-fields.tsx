import { Choice, TextField, timeStageLabels } from "@/features/home"

import type { Examination } from "../api/examinations"

const COUNTED = "counted"
const { early_recovery, late_recovery, chronic } = timeStageLabels
const options = {
  [COUNTED]: "Theo ngày khởi phát",
  early_recovery,
  late_recovery,
  chronic,
}

export type TimeStageOverride = Exclude<keyof typeof options, typeof COUNTED>

export function TimeStageFields({
  override,
  reason,
  last,
  isMain,
  isFresh,
  onOverride,
  onReason,
}: {
  override: TimeStageOverride | null
  reason: string
  last?: Examination
  isMain: boolean
  isFresh: boolean
  onOverride: (override: TimeStageOverride | null) => void
  onReason: (reason: string) => void
}) {
  const before = last?.time_stage && timeStageLabels[last.time_stage]
  const wasOverridden = last?.time_stage_source === "override"
  const hints = [
    !isMain && "Bác sĩ chính sẽ xác nhận trước khi giai đoạn này có hiệu lực.",
    isFresh && "Khởi phát chưa quá 24 giờ nên vẫn xử trí như cấp cứu.",
  ].filter(Boolean)
  return (
    <>
      <Choice
        label="Giai đoạn theo thời gian"
        hint={
          before
            ? `Lần trước: ${before.toLowerCase()}${wasOverridden ? ", bác sĩ tự chọn" : ""}`
            : undefined
        }
        options={options}
        value={override ?? COUNTED}
        onChange={(picked) => onOverride(picked === COUNTED ? null : picked)}
      />
      {override && (
        <div className="px-3 py-1.5">
          <TextField
            label="Lý do chọn giai đoạn khác với ngày khởi phát"
            hint={hints.join(" ") || undefined}
            required
            error="Hãy ghi lý do chọn giai đoạn này."
            value={reason}
            onChange={onReason}
          />
        </div>
      )}
    </>
  )
}
