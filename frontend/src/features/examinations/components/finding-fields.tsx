import { Checkbox } from "@/components/ui/checkbox"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { Choice, FieldCheck, limbLabels } from "@/features/home"

import type { Finding } from "../api/examinations"
import {
  answerKey,
  describeFinding,
  limbsOf,
  questionGroups,
  rareQuestions,
  regionLabels,
} from "../findings"
import type { Answers, Question } from "../findings"

const UNKNOWN = "unknown"
const yesNoUnknown = { yes: "Có", no: "Không", [UNKNOWN]: "Chưa rõ" }
const strengths = ["0", "1", "2", "3", "4", "5"].map((grade) => ({
  value: grade,
  label: `Bậc ${grade}`,
}))
const yesNo = [
  { value: "yes", label: "Có" },
  { value: "no", label: "Không" },
]
const heartFailureClasses = ["1", "2", "3", "4"].map((grade) => ({
  value: grade,
  label: `Độ ${grade}`,
}))

type FieldProps = {
  question: Question
  answers: Answers
  last: Array<Finding>
  isRare?: boolean
  onAnswer: (key: string, answer: string | undefined) => void
}

export function FindingFields({
  answers,
  last,
  onChange,
}: {
  answers: Answers
  last: Array<Finding>
  onChange: (answers: Answers) => void
}) {
  const fieldsOf = (questions: Array<Question>, isRare = false) =>
    questions.map((question) => (
      <FindingField
        key={question.code}
        question={question}
        answers={answers}
        last={last}
        isRare={isRare}
        onAnswer={(key, answer) => onChange({ ...answers, [key]: answer })}
      />
    ))
  return (
    <>
      {questionGroups.map(({ title, questions }) => (
        <div key={title} role="group" aria-label={title} className="mt-2">
          <p className="px-3 pt-2 text-xs font-medium text-muted-foreground">
            {title}
          </p>
          {fieldsOf(questions)}
        </div>
      ))}
      <details className="mt-2">
        <summary className="flex min-h-11 cursor-pointer items-center rounded-lg px-3 text-sm text-muted-foreground outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
          {rareQuestions.length} câu hỏi ít gặp, chỉ cần cho một số bài tập
        </summary>
        {fieldsOf(rareQuestions, true)}
      </details>
    </>
  )
}

function FindingField(props: FieldProps) {
  const { question, answers, last, isRare, onAnswer } = props
  const { code, label, place } = question
  const before = describeFinding(last, code)
    .map((it) => (it.place ? `${it.place} ${it.text}` : it.text))
    .join(", ")
  const hint = before ? `Lần trước: ${before.toLowerCase()}` : undefined
  if (place === "limbs" || place === "arms") {
    return <LimbFields {...props} hint={hint} />
  }

  const isYes = answers[code] === "yes"
  const picked = Object.keys(regionLabels).filter(
    (region) => answers[answerKey(code, region)]
  )
  return (
    <>
      <Choice
        label={label}
        hint={hint}
        options={yesNoUnknown}
        value={(answers[code] ?? UNKNOWN) as keyof typeof yesNoUnknown}
        onChange={(answer) =>
          onAnswer(code, answer === UNKNOWN ? undefined : answer)
        }
      />
      {place === "regions" && isYes && (
        <FieldCheck
          role="group"
          data-required={!isRare || undefined}
          aria-label={`${label}: chọn mọi vùng bị`}
          error="Hãy chọn ít nhất một vùng."
          className="flex flex-wrap gap-x-4 gap-y-2 rounded-lg px-3 pt-1 pb-2 text-sm has-aria-invalid:ring-1 has-aria-invalid:ring-destructive"
        >
          <span className="text-muted-foreground">Chọn mọi vùng bị:</span>
          {Object.entries(regionLabels).map(([region, text]) => (
            <label
              key={region}
              className="flex cursor-pointer items-center gap-2"
            >
              <Checkbox
                required={!isRare && picked.length === 0}
                checked={picked.includes(region)}
                onCheckedChange={(isChecked) =>
                  onAnswer(
                    answerKey(code, region),
                    isChecked ? "yes" : undefined
                  )
                }
              />
              {text}
            </label>
          ))}
        </FieldCheck>
      )}
      {code === "heart_failure" && isYes && (
        <div className="flex items-center justify-end gap-2 px-3 pb-2 text-sm">
          <AnswerSelect
            label="Độ suy tim"
            options={heartFailureClasses}
            value={answers[answerKey(code, "grade")]}
            onChange={(grade) => onAnswer(answerKey(code, "grade"), grade)}
          />
        </div>
      )}
    </>
  )
}

function LimbFields({
  question,
  answers,
  hint,
  onAnswer,
}: FieldProps & { hint?: string }) {
  const { code, label } = question
  const options = code === "muscle_strength" ? strengths : yesNo
  return (
    <div role="group" aria-label={label} className="px-3 py-1.5 text-sm">
      <p>
        {label}
        {hint && <span className="text-muted-foreground"> · {hint}</span>}
      </p>
      <div className="mt-1 grid grid-cols-2 gap-3 sm:grid-cols-4">
        {limbsOf(question).map((region) => (
          <AnswerSelect
            key={region}
            label={limbLabels[region]}
            options={options}
            value={answers[answerKey(code, region)]}
            onChange={(answer) => onAnswer(answerKey(code, region), answer)}
          />
        ))}
      </div>
    </div>
  )
}

function AnswerSelect({
  label,
  options,
  value,
  onChange,
}: {
  label: string
  options: Array<{ value: string; label: string }>
  value: string | undefined
  onChange: (value: string | undefined) => void
}) {
  return (
    <label className="min-w-0 space-y-1 text-xs text-muted-foreground">
      {label}
      <NativeSelect
        className="w-full"
        value={value ?? ""}
        onChange={(event) => onChange(event.target.value || undefined)}
      >
        <NativeSelectOption value="">Chưa rõ</NativeSelectOption>
        {options.map((option) => (
          <NativeSelectOption key={option.value} value={option.value}>
            {option.label}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </label>
  )
}
