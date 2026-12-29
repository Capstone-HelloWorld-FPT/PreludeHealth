import { Checkbox } from "@/components/ui/checkbox"
import { cn } from "@/lib/utils"

import type { ExerciseOption } from "../api/training"

export const groupLabels: Record<ExerciseOption["group"], string> = {
  suitable: "Phù hợp",
  caution: "Thận trọng",
  missing_data: "Thiếu dữ liệu",
  not_yet: "Chưa tới lúc",
  locked: "Bị khóa",
}

const notStatedNotes = {
  locks: "Tài liệu không ghi khi nào không được tập.",
  cautions: "Tài liệu không ghi khi nào cần thận trọng.",
}

export const exerciseKey = (it: {
  technique_id: string
  body_region: string
}) => `${it.technique_id}:${it.body_region}`

export const mayBeUsed = ({ group }: ExerciseOption) =>
  group === "suitable" || group === "caution"

export function OptionRow({
  option,
  isChosen,
  onChoose,
}: {
  option: ExerciseOption
  isChosen: boolean
  onChoose: (isChosen: boolean) => void
}) {
  const isAllowed = mayBeUsed(option)
  const notes = [
    ...option.reasons,
    ...option.not_stated.map((column) => notStatedNotes[column]),
  ]
  return (
    <label
      className={cn(
        "flex min-h-11 items-start gap-3 rounded-lg px-3 py-1.5 text-sm",
        isAllowed ? "cursor-pointer hover:bg-muted/50" : "text-muted-foreground"
      )}
    >
      <Checkbox
        className="mt-0.5"
        checked={isChosen}
        disabled={!isAllowed}
        onCheckedChange={onChoose}
      />
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{option.name}</span>
        {notes.map((note) => (
          <span key={note} className="block text-muted-foreground">
            {note}
          </span>
        ))}
        {option.reasons.length > 0 && option.procedure_number && (
          <span className="block text-xs text-muted-foreground">
            Quy trình {option.procedure_number}
          </span>
        )}
      </span>
      <span
        className={cn(
          "shrink-0",
          option.group === "suitable" ? "text-cite" : "text-muted-foreground",
          option.group === "caution" && "text-destructive"
        )}
      >
        {groupLabels[option.group]}
      </span>
    </label>
  )
}
