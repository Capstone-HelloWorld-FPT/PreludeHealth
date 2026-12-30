import { useId, useState } from "react"
import type { ReactNode } from "react"
import { TriangleAlertIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  RequiredNote,
  BackButton,
  Choice,
  FieldCheck,
  FormError,
  Labelled,
  TextField,
  addDays,
  checkFields,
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

import { useUploadDischargePaper } from "../api/examinations"
import type { Answer, Examination, Fitness } from "../api/examinations"
import { toFindings } from "../findings"
import type { Answers } from "../findings"
import { FindingFields } from "./finding-fields"
import { FitnessFields, newFitness, toFitnessInput } from "./fitness-fields"
import type { FitnessDraft } from "./fitness-fields"
import { TimeStageFields } from "./time-stage-fields"
import type { TimeStageOverride } from "./time-stage-fields"

type SaveOptions = { isToAssess?: boolean; isDiagnosisOnly?: boolean }

const DAY = 24 * 60 * 60 * 1000
const yesNo: Record<Answer, string> = { yes: "Có", no: "Không" }

function clinicNow() {
  const now = new Date().toISOString()
  return `${dayOf(now)}T${formatTime(now)}`
}

/**
 * A new examination. What rarely changes is filled in from the last one; what a
 * doctor has to look at again isn't.
 */
export function ExaminationForm({
  episodeId,
  visitId,
  isMain,
  last,
  fitness: fitnessInForce,
  lastFitness,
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
  fitness?: Fitness
  lastFitness?: Fitness
  onCancel: () => void
  onDone: () => void | Promise<void>
  /** Orders an assessment next, for whoever may order one. The visit stays open for the scores. */
  onSavedToAssess?: () => void
  onEmergency: (examination: Examination) => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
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
  const [fitness, setFitness] = useState(() =>
    newFitness(lastFitness, fitnessInForce)
  )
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
  const upload = useUploadDischargePaper()
  const isPending = upload.isPending || save.isPending || saveToAssess.isPending

  const isStroke = stroke === "yes"
  const onsetDay = text.onset.slice(0, 10)
  const onset = isHourUnknown ? onsetDay && `${onsetDay}T00:00` : text.onset
  const onsetAt = onset.includes("T") ? toInstant(onset) : undefined
  const [openedAt] = useState(() => Date.now())
  const [latestOnset, setLatestOnset] = useState(clinicNow)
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

  function submit(options: SaveOptions = {}) {
    const isPaperNeeded =
      decidesFitness &&
      !options.isDiagnosisOnly &&
      fitness.decision !== "later" &&
      fitness.issuer !== ""
    if (!fitness.paperFile || !isPaperNeeded) {
      store(fitness, options)
      return
    }
    upload.mutate(fitness.paperFile, {
      onSuccess: (paperFileId) => {
        const uploaded = { ...fitness, paperFileId, paperFile: null }
        setFitness(uploaded)
        store(uploaded, options)
      },
    })
  }

  function store(
    decided: FitnessDraft,
    { isToAssess = false, isDiagnosisOnly = false }: SaveOptions
  ) {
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
          decidesFitness && !isDiagnosisOnly
            ? toFitnessInput(decided)
            : undefined,
      },
    })
  }

  function saveAndAssess(form: HTMLFormElement) {
    const fields = [...form.elements]
    const isComplete = fields.every(
      (element) => (element as HTMLInputElement).validity.valid
    )
    if (last || isComplete) {
      if (checkFields(fields)) submit({ isToAssess: true })
      return
    }
    const needed = fields.filter((element) => {
      const { name, validity } = element as HTMLInputElement
      const isSentWrong = !validity.valid && !validity.valueMissing
      return name === "diagnosis" || name === "new-stroke" || isSentWrong
    })
    if (checkFields(needed)) {
      submit({ isToAssess: true, isDiagnosisOnly: true })
    }
  }

  return (
    <form
      aria-label="Lần khám mới"
      noValidate
      onSubmit={(event) => {
        event.preventDefault()
        if (checkFields(event.currentTarget.elements)) submit()
      }}
    >
      <div className="mt-4 px-3">
        <BackButton onBack={onCancel} />
      </div>
      <Section title="Chẩn đoán">
        <div className="px-3 py-1.5">
          <Labelled
            label="Chẩn đoán"
            htmlFor={`${id}-diagnosis`}
            error="Hãy nhập chẩn đoán."
          >
            <Input
              {...field("diagnosis")}
              name="diagnosis"
              required
              pattern=".*\S.*"
              maxLength={2000}
            />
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
              error="Hãy chọn loại đột quỵ."
              options={strokeTypeLabels}
              value={type}
              onChange={setType}
            />
            <Choice
              label="Bên bị ảnh hưởng"
              required
              error="Hãy chọn bên bị ảnh hưởng."
              options={sideLabels}
              value={side}
              onChange={setSide}
            />
            <FieldCheck
              error={
                isHourUnknown
                  ? "Hãy nhập thời điểm khởi phát, không muộn hơn hôm nay."
                  : "Hãy nhập thời điểm khởi phát, không muộn hơn lúc này."
              }
              className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-3 py-1.5 text-sm"
            >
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
                    onChange={(event) => {
                      setLatestOnset(clinicNow())
                      field("onset").onChange(event)
                    }}
                    type="datetime-local"
                    required
                    max={latestOnset}
                    className="w-52"
                  />
                )}
              </span>
            </FieldCheck>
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
          name="new-stroke"
          required
          error="Hãy chọn Có hoặc Không."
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
            error="Hãy chọn giai đoạn lâm sàng."
            options={stageLabels}
            value={stage}
            onChange={setStage}
          />
          <div className="px-3 py-1.5">
            <TextField
              label="Lý do chọn giai đoạn"
              required
              error="Hãy ghi lý do chọn giai đoạn."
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
          <Labelled
            label="NIHSS, 0–42"
            htmlFor={`${id}-nihss`}
            error="Hãy nhập số từ 0 đến 42."
          >
            <Input {...field("nihss")} type="number" min={0} max={42} />
          </Labelled>
          <Labelled
            label="mRS, 0–6"
            htmlFor={`${id}-mrs`}
            error="Hãy nhập số từ 0 đến 6."
          >
            <Input {...field("mrs")} type="number" min={0} max={6} />
          </Labelled>
          <Labelled
            label="Barthel, 0–100"
            htmlFor={`${id}-barthel`}
            error="Hãy nhập Barthel từ 0 đến 100, chia hết cho 5."
          >
            <Input
              {...field("barthel")}
              type="number"
              min={0}
              max={100}
              step={5}
              required={text.fim !== ""}
            />
          </Labelled>
          <Labelled
            label="FIM, 18–126"
            htmlFor={`${id}-fim`}
            error="Hãy nhập số từ 18 đến 126."
          >
            <Input {...field("fim")} type="number" min={18} max={126} />
          </Labelled>
        </div>
      </Section>

      {decidesFitness && (
        <Section title="Điều trị ngoại trú">
          <FitnessFields value={fitness} onChange={setFitness} />
        </Section>
      )}

      <div className="mt-6 space-y-4 px-3">
        <FormError error={upload.error ?? save.error ?? saveToAssess.error} />
        <RequiredNote />
        <div className="flex flex-wrap justify-end gap-2">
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
