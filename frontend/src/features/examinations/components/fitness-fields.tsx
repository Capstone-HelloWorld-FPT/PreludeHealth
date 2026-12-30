import { useId } from "react"

import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import { Choice, Labelled, TextField, clinicToday } from "@/features/home"

import type { Answer, Fitness } from "../api/examinations"

export type FitnessDraft = {
  decision: Answer | "later"
  reason: string
  comorbidities: string
  hasNoComorbidity: boolean
  medicines: string
  takesNoMedicine: boolean
  issuer: string
  paperDate: string
  noPaper: string
  paperFileId: string | null
  paperFile: File | null
}

export function newFitness(last?: Fitness, inForce?: Fitness): FitnessDraft {
  return {
    decision: "later",
    reason: "",
    comorbidities: last?.comorbidities.join("\n") ?? "",
    hasNoComorbidity: false,
    medicines: last?.current_medicines.join("\n") ?? "",
    takesNoMedicine: false,
    issuer: inForce?.discharge_paper_issuer ?? "",
    paperDate: inForce?.discharge_paper_date ?? "",
    noPaper: inForce?.no_discharge_paper_reason ?? "",
    paperFileId: inForce?.discharge_paper_file_id ?? null,
    paperFile: null,
  }
}

export function toFitnessInput(draft: FitnessDraft) {
  if (draft.decision === "later") return undefined
  const { issuer } = draft
  return {
    is_fit: draft.decision === "yes",
    reason: draft.reason,
    comorbidities: draft.hasNoComorbidity
      ? []
      : draft.comorbidities.split("\n"),
    current_medicines: draft.takesNoMedicine ? [] : draft.medicines.split("\n"),
    discharge_paper_file_id: (issuer && draft.paperFileId) || undefined,
    discharge_paper_issuer: issuer || undefined,
    discharge_paper_date: (issuer && draft.paperDate) || undefined,
    no_discharge_paper_reason: issuer ? undefined : draft.noPaper || undefined,
  }
}

const decisions = { yes: "Có", no: "Không", later: "Quyết định sau" } as const

export function FitnessFields({
  value,
  onChange,
}: {
  value: FitnessDraft
  onChange: (value: FitnessDraft) => void
}) {
  const id = useId()
  const set = (change: Partial<FitnessDraft>) =>
    onChange({ ...value, ...change })
  const field = (name: "reason" | "issuer" | "paperDate" | "noPaper") => ({
    id: `${id}-${name}`,
    value: value[name],
    onChange: (event: { target: { value: string } }) =>
      set({ [name]: event.target.value }),
  })

  return (
    <>
      <Choice
        label="Có an toàn để điều trị ngoại trú?"
        options={decisions}
        value={value.decision}
        onChange={(decision) => set({ decision })}
      />
      {value.decision !== "later" && (
        <div className="grid gap-4 px-3 py-1.5 sm:grid-cols-2">
          {value.decision === "no" && (
            <p className="text-sm text-muted-foreground sm:col-span-2">
              Lộ trình đang chạy sẽ tạm dừng. Giới thiệu người bệnh đến nơi phù
              hợp, rồi đóng đợt điều trị với lý do chuyển tuyến.
            </p>
          )}
          <div className="sm:col-span-2">
            <Labelled
              label="Lý do"
              htmlFor={`${id}-reason`}
              error="Hãy ghi lý do."
            >
              <Input
                {...field("reason")}
                required
                pattern=".*\S.*"
                maxLength={2000}
              />
            </Labelled>
          </div>
          <ListOrNone
            label="Bệnh kèm theo (mỗi dòng một bệnh)"
            error="Hãy ghi bệnh kèm theo, hoặc chọn Không có bệnh kèm theo."
            noneLabel="Không có bệnh kèm theo"
            value={value.comorbidities}
            isNone={value.hasNoComorbidity}
            onChange={(comorbidities) => set({ comorbidities })}
            onNone={(hasNoComorbidity) => set({ hasNoComorbidity })}
          />
          <ListOrNone
            label="Thuốc đang dùng (mỗi dòng một thuốc)"
            error="Hãy ghi thuốc đang dùng, hoặc chọn Không dùng thuốc."
            noneLabel="Không dùng thuốc"
            value={value.medicines}
            isNone={value.takesNoMedicine}
            onChange={(medicines) => set({ medicines })}
            onNone={(takesNoMedicine) => set({ takesNoMedicine })}
          />
          <Labelled label="Nơi cấp giấy ra viện" htmlFor={`${id}-issuer`}>
            <Input {...field("issuer")} maxLength={200} />
          </Labelled>
          {value.issuer ? (
            <>
              <Labelled
                label="Ngày cấp"
                htmlFor={`${id}-paperDate`}
                error="Hãy chọn ngày cấp, không muộn hơn hôm nay."
              >
                <Input
                  {...field("paperDate")}
                  type="date"
                  required
                  max={clinicToday()}
                />
              </Labelled>
              <div className="space-y-2 sm:col-span-2">
                <Labelled
                  label="Ảnh hoặc bản quét giấy ra viện"
                  htmlFor={`${id}-paperFile`}
                >
                  <Input
                    id={`${id}-paperFile`}
                    type="file"
                    accept="application/pdf,image/jpeg,image/png"
                    onChange={(event) =>
                      set({ paperFile: event.target.files?.[0] ?? null })
                    }
                  />
                </Labelled>
                {value.paperFileId && !value.paperFile && (
                  <p className="text-sm text-muted-foreground">
                    Đang dùng ảnh đã lưu. Chọn tệp khác để thay.
                  </p>
                )}
              </div>
            </>
          ) : (
            <Labelled
              label="Lý do không có giấy ra viện"
              htmlFor={`${id}-noPaper`}
              error="Hãy ghi lý do không có giấy ra viện."
            >
              <Input
                {...field("noPaper")}
                required={value.decision === "yes"}
                pattern=".*\S.*"
                maxLength={500}
              />
            </Labelled>
          )}
        </div>
      )}
    </>
  )
}

function ListOrNone({
  label,
  error,
  noneLabel,
  value,
  isNone,
  onChange,
  onNone,
}: {
  label: string
  error: string
  noneLabel: string
  value: string
  isNone: boolean
  onChange: (value: string) => void
  onNone: (isNone: boolean) => void
}) {
  return (
    <div className="space-y-2">
      {!isNone && (
        <TextField
          label={label}
          required
          error={error}
          value={value}
          onChange={onChange}
        />
      )}
      <label className="flex cursor-pointer items-center gap-2 text-sm">
        <Checkbox checked={isNone} onCheckedChange={onNone} />
        {noneLabel}
      </label>
    </div>
  )
}
