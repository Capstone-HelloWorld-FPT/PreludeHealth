import { useId, useState } from "react"
import type { ReactNode } from "react"
import { TriangleAlertIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  Choice,
  FormError,
  Labelled,
  TextField,
  addDays,
  clinicToday,
  dayOf,
  formatTime,
  sideLabels,
  stageLabels,
  strokeTypeLabels,
  toInstant,
  useChange,
} from "@/features/home"
import type { ClinicalStage } from "@/features/home"

import type { Answer, Examination } from "../api/examinations"
import { toFindings } from "../findings"
import type { Answers } from "../findings"
import { FindingFields } from "./finding-fields"
import { TimeStageFields } from "./time-stage-fields"
import type { TimeStageOverride } from "./time-stage-fields"

const DAY = 24 * 60 * 60 * 1000
const yesNo: Record<Answer, string> = { yes: "Có", no: "Không" }

/**
 * A new examination. What rarely changes is filled in from the last one; what a
 * doctor has to look at again isn't.
 */
export function ExaminationForm({
  episodeId,
  visitId,
  isMain,
  last,
  onCancel,
  onDone,
  onSavedToAssess,
  onEmergency,
}: {
  episodeId: string
  /** The visit that saving completes. */
  visitId?: string
  isMain: boolean
  last?: Examination
  onCancel: () => void
  onDone: () => void | Promise<void>
  /** Orders an assessment next, for whoever may order one. The visit stays open for the scores. */
  onSavedToAssess?: () => void
  onEmergency: (examination: Examination) => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const fitness = last?.outpatient_fitness
  const [text, setText] = useState({
    diagnosis: last?.diagnosis ?? "",
    onset: last?.onset_at
      ? `${dayOf(last.onset_at)}T${formatTime(last.onset_at)}`
      : "",
    stageReason: "",
    timeStageReason: "",
    nihss: "",
    mrs: "",
    barthel: "",
    fim: "",
    fitReason: "",
    comorbidities: fitness?.comorbidities.join("\n") ?? "",
    medicines: fitness?.current_medicines.join("\n") ?? "",
    issuer: fitness?.discharge_paper_issuer ?? "",
    paperDate: fitness?.discharge_paper_date ?? "",
    noPaper: fitness?.no_discharge_paper_reason ?? "",
  })
  const [isEstimated, setIsEstimated] = useState(last?.onset_estimated ?? false)
  const [isHourUnknown, setIsHourUnknown] = useState(
    last?.onset_hour_unknown ?? false
  )
  const [stroke, setStroke] = useState<Answer>(
    last?.is_stroke === false ? "no" : "yes"
  )
  const [type, setType] = useState(last?.stroke_type ?? null)
  const [side, setSide] = useState(last?.affected_side ?? null)
  const [stage, setStage] = useState<ClinicalStage | null>(null)
  const [timeStage, setTimeStage] = useState<TimeStageOverride | null>(null)
  const [newStroke, setNewStroke] = useState<Answer | null>(null)
  const [answers, setAnswers] = useState<Answers>({})
  const [fit, setFit] = useState<Answer | "later">("later")
  const save = useChange<{ examination: Examination }>({
    success: "Đã lưu lần khám.",
    onDone: ({ examination }) =>
      examination.is_emergency ? onEmergency(examination) : onDone(),
  })
  const saveToAssess = useChange<{ examination: Examination }>({
    success: "Đã lưu lần khám.",
    onDone: ({ examination }) =>
      examination.is_emergency ? onEmergency(examination) : onSavedToAssess?.(),
  })
  const isPending = save.isPending || saveToAssess.isPending
  const [lacksDiagnosis, setLacksDiagnosis] = useState(false)

  const isStroke = stroke === "yes"
  const onsetDay = text.onset.slice(0, 10)
  const onset = isHourUnknown ? onsetDay && `${onsetDay}T00:00` : text.onset
  const onsetAt = onset.includes("T") ? toInstant(onset) : undefined
  const [openedAt] = useState(() => Date.now())
  const mayBeFresh = isHourUnknown
    ? onsetDay >= addDays(clinicToday(), -1)
    : onsetAt !== undefined && openedAt - Date.parse(onsetAt) < DAY
  const isFresh = isStroke && onsetAt !== undefined && mayBeFresh
  const isEmergency = newStroke === "yes" || isFresh
  const decidesFitness = isMain && !isEmergency

  const field = (name: keyof typeof text) => ({
    id: `${id}-${name}`,
    value: text[name],
    onChange: (event: { target: { value: string } }) =>
      setText({ ...text, [name]: event.target.value }),
  })
  const area = (name: keyof typeof text) => ({
    value: text[name],
    onChange: (value: string) => setText({ ...text, [name]: value }),
  })
  const score = (value: string) => (value ? Number(value) : undefined)

  function submit({ isToAssess = false, isDiagnosisOnly = false } = {}) {
    const { mutate } = isToAssess ? saveToAssess : save
    mutate({
      method: "POST",
      path: `/api/episodes/${episodeId}/examinations`,
      body: {
        client_key: clientKey,
        visit_id: isToAssess ? undefined : visitId,
        diagnosis: text.diagnosis,
        is_stroke: isStroke,
        ...(isStroke && {
          onset_at: onsetAt,
          onset_estimated: isEstimated,
          onset_hour_unknown: isHourUnknown,
          stroke_type: type ?? undefined,
          affected_side: side ?? undefined,
          clinical_stage: stage ?? undefined,
          stage_reason: text.stageReason || undefined,
          time_stage_override: timeStage ?? undefined,
          time_stage_reason: (timeStage && text.timeStageReason) || undefined,
        }),
        is_new_stroke_suspected: newStroke === "yes",
        nihss: score(text.nihss),
        mrs: score(text.mrs),
        barthel: score(text.barthel),
        fim: score(text.fim),
        is_diagnosis_only: isDiagnosisOnly || undefined,
        findings: toFindings(answers),
        outpatient_fitness:
          decidesFitness && fit !== "later" && !isDiagnosisOnly
            ? {
                is_fit: fit === "yes",
                reason: text.fitReason,
                comorbidities: text.comorbidities.split("\n"),
                current_medicines: text.medicines.split("\n"),
                discharge_paper_issuer: text.issuer || undefined,
                discharge_paper_date:
                  (text.issuer && text.paperDate) || undefined,
                no_discharge_paper_reason: text.issuer
                  ? undefined
                  : text.noPaper || undefined,
              }
            : undefined,
      },
    })
  }

  function saveAndAssess(form: HTMLFormElement) {
    setLacksDiagnosis(false)
    const mayBeginOnly = !last && !form.checkValidity()
    if (!mayBeginOnly) {
      if (form.reportValidity()) submit({ isToAssess: true })
      return
    }
    if (text.diagnosis.trim() && newStroke) {
      submit({ isToAssess: true, isDiagnosisOnly: true })
    } else {
      setLacksDiagnosis(true)
    }
  }

  return (
    <form
      aria-label="Lần khám mới"
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      <Section title="Chẩn đoán">
        <div className="px-3 py-1.5">
          <Labelled label="Chẩn đoán" htmlFor={`${id}-diagnosis`}>
            <Input {...field("diagnosis")} required maxLength={2000} />
          </Labelled>
        </div>
        <Choice
          label="Có phải đột quỵ không?"
          options={yesNo}
          value={stroke}
          onChange={setStroke}
        />
        {isStroke && (
          <>
            <Choice
              label="Loại"
              required
              options={strokeTypeLabels}
              value={type}
              onChange={setType}
            />
            <Choice
              label="Bên bị ảnh hưởng"
              required
              options={sideLabels}
              value={side}
              onChange={setSide}
            />
            <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-3 py-1.5 text-sm">
              <label htmlFor={`${id}-onset`}>Thời điểm khởi phát</label>
              <span className="flex flex-wrap items-center gap-4">
                <label className="flex cursor-pointer items-center gap-2 text-muted-foreground">
                  <Checkbox
                    checked={isHourUnknown}
                    onCheckedChange={setIsHourUnknown}
                  />
                  Không rõ giờ
                </label>
                <label className="flex cursor-pointer items-center gap-2 text-muted-foreground">
                  <Checkbox
                    checked={isEstimated}
                    onCheckedChange={setIsEstimated}
                  />
                  Ước tính
                </label>
                {isHourUnknown ? (
                  <Input
                    {...field("onset")}
                    value={onsetDay}
                    type="date"
                    required
                    max={clinicToday()}
                    className="w-52"
                  />
                ) : (
                  <Input
                    {...field("onset")}
                    type="datetime-local"
                    required
                    max={`${clinicToday()}T23:59`}
                    className="w-52"
                  />
                )}
              </span>
            </div>
            <TimeStageFields
              override={timeStage}
              reason={text.timeStageReason}
              last={last}
              isMain={isMain}
              isFresh={isFresh}
              onOverride={setTimeStage}
              onReason={area("timeStageReason").onChange}
            />
          </>
        )}
        <Choice
          label="Có nghi đột quỵ mới không?"
          required
          options={yesNo}
          value={newStroke}
          onChange={setNewStroke}
        />
        {isEmergency && (
          <Alert variant="destructive" className="my-2">
            <TriangleAlertIcon aria-hidden />
            <AlertTitle>
              <a href="tel:113" className="underline">
                Gọi 113 ngay
              </a>
            </AlertTitle>
            <AlertDescription>
              {isFresh &&
                isHourUnknown &&
                "Không rõ giờ khởi phát nên có thể chưa quá 24 giờ. "}
              Lưu lần khám để tạm dừng lộ trình
              {isMain ? "" : " và báo bác sĩ chính"}.
            </AlertDescription>
          </Alert>
        )}
      </Section>

      {isStroke && (
        <Section title="Giai đoạn lâm sàng">
          <Choice
            label="Giai đoạn lâm sàng"
            hint={
              last?.clinical_stage
                ? `Lần trước: ${stageLabels[last.clinical_stage].toLowerCase()}`
                : undefined
            }
            required
            options={stageLabels}
            value={stage}
            onChange={setStage}
          />
          <div className="px-3 py-1.5">
            <TextField
              label="Lý do chọn giai đoạn"
              required
              hint={
                isMain
                  ? undefined
                  : "Bác sĩ chính sẽ xác nhận giai đoạn bạn chọn."
              }
              {...area("stageReason")}
            />
          </div>
        </Section>
      )}

      <Section title="Vận động và an toàn">
        <FindingFields
          answers={answers}
          last={last?.findings ?? []}
          onChange={setAnswers}
        />
      </Section>

      <Section title="Thang điểm">
        <div className="grid grid-cols-2 gap-4 px-3 py-1.5 sm:grid-cols-4">
          <Labelled label="NIHSS, 0–42" htmlFor={`${id}-nihss`}>
            <Input {...field("nihss")} type="number" min={0} max={42} />
          </Labelled>
          <Labelled label="mRS, 0–6" htmlFor={`${id}-mrs`}>
            <Input {...field("mrs")} type="number" min={0} max={6} />
          </Labelled>
          <Labelled label="Barthel, 0–100" htmlFor={`${id}-barthel`}>
            <Input
              {...field("barthel")}
              type="number"
              min={0}
              max={100}
              step={5}
              required={text.fim !== ""}
            />
          </Labelled>
          <Labelled label="FIM, 18–126" htmlFor={`${id}-fim`}>
            <Input {...field("fim")} type="number" min={18} max={126} />
          </Labelled>
        </div>
      </Section>

      {decidesFitness && (
        <Section title="Điều trị ngoại trú">
          <Choice
            label="Có an toàn để điều trị ngoại trú?"
            options={{ ...yesNo, later: "Quyết định sau" }}
            value={fit}
            onChange={setFit}
          />
          {fit !== "later" && (
            <div className="grid gap-4 px-3 py-1.5 sm:grid-cols-2">
              <div className="sm:col-span-2">
                <Labelled label="Lý do" htmlFor={`${id}-fitReason`}>
                  <Input {...field("fitReason")} required maxLength={2000} />
                </Labelled>
              </div>
              <TextField
                label="Bệnh kèm theo (mỗi dòng một bệnh)"
                {...area("comorbidities")}
              />
              <TextField
                label="Thuốc đang dùng (mỗi dòng một thuốc)"
                {...area("medicines")}
              />
              <Labelled label="Nơi cấp giấy ra viện" htmlFor={`${id}-issuer`}>
                <Input {...field("issuer")} maxLength={200} />
              </Labelled>
              {text.issuer ? (
                <Labelled label="Ngày cấp" htmlFor={`${id}-paperDate`}>
                  <Input
                    {...field("paperDate")}
                    type="date"
                    required
                    max={clinicToday()}
                  />
                </Labelled>
              ) : (
                <Labelled
                  label="Lý do không có giấy ra viện"
                  htmlFor={`${id}-noPaper`}
                >
                  <Input
                    {...field("noPaper")}
                    required={fit === "yes"}
                    maxLength={500}
                  />
                </Labelled>
              )}
            </div>
          )}
        </Section>
      )}

      <div className="mt-6 space-y-4 px-3">
        <FormError error={save.error ?? saveToAssess.error} />
        {lacksDiagnosis && (
          <p role="alert" className="text-sm text-destructive">
            Hãy nhập chẩn đoán và trả lời có nghi đột quỵ mới không, rồi chỉ
            định lượng giá.
          </p>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" onClick={onCancel}>
            Hủy
          </Button>
          {onSavedToAssess && (
            // Not a submit button: the first one of a form is what the Enter key presses.
            <Button
              variant="outline"
              disabled={isPending}
              onClick={(event) => {
                if (event.currentTarget.form)
                  saveAndAssess(event.currentTarget.form)
              }}
            >
              Lưu và chỉ định lượng giá
            </Button>
          )}
          <Button type="submit" disabled={isPending}>
            {visitId ? "Lưu và hoàn tất lịch khám" : "Lưu"}
          </Button>
        </div>
      </div>
    </form>
  )
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mt-6">
      <h3 className="mb-1 flex h-9 items-center rounded-lg bg-muted/70 px-3 text-sm font-medium">
        {title}
      </h3>
      {children}
    </section>
  )
}
