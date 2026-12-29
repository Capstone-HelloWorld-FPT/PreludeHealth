import { ArrowDownIcon, ArrowUpIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { GroupNote } from "@/features/home"

import type { ExerciseOption } from "../api/training"
import { exerciseKey } from "./exercise-options"

type Exercise = Pick<ExerciseOption, "technique_id" | "body_region">
type Chosen = Exercise & { sources: Array<number> }

function needs(
  options: Array<ExerciseOption>,
  techniqueId: string,
  first: string
): boolean {
  const option = options.find((it) => it.technique_id === techniqueId)
  return (option?.prerequisites ?? []).some(
    (before) => before === first || needs(options, before, first)
  )
}

export function DraftOrder<T extends Chosen>({
  chosen,
  options,
  onChange,
}: {
  chosen: Array<T>
  options: Array<ExerciseOption>
  onChange: (chosen: Array<T>) => void
}) {
  const optionOf = (exercise: Exercise) =>
    options.find((option) => exerciseKey(option) === exerciseKey(exercise))
  const nameOf = (exercise: Exercise) => optionOf(exercise)?.name ?? ""

  const warnings = chosen.flatMap((earlier, i) =>
    chosen
      .slice(i + 1)
      .filter((later) =>
        needs(options, earlier.technique_id, later.technique_id)
      )
      .map((later) => `${nameOf(earlier)} đang xếp trước ${nameOf(later)}.`)
  )

  const place = (exercise: Exercise) => {
    const option = optionOf(exercise)
    return option?.has_order_basis ? option.step : Infinity
  }
  const suggested = [...chosen].sort((a, b) =>
    place(a) === place(b) ? 0 : place(a) - place(b)
  )
  const isAsSuggested = suggested.every((it, i) => it === chosen[i])

  const swapWithNext = (i: number) => {
    const swapped = [...chosen]
    swapped[i] = chosen[i + 1]
    swapped[i + 1] = chosen[i]
    onChange(swapped)
  }

  return (
    <section aria-label="Thứ tự tập" className="mt-4">
      <div className="flex min-h-9 items-center justify-between gap-4 px-3">
        <h3 className="text-sm font-medium">Thứ tự tập</h3>
        {!isAsSuggested && (
          <Button
            variant="outline"
            size="sm"
            onClick={() => onChange(suggested)}
          >
            Xếp theo gợi ý
          </Button>
        )}
      </div>
      <ol>
        {chosen.map((exercise, i) => {
          const name = nameOf(exercise)
          const notes = [
            !optionOf(exercise)?.has_order_basis &&
              "Chưa có căn cứ thứ tự trong tài liệu",
            exercise.sources.length === 0 &&
              "Bác sĩ tự thêm, không kèm tài liệu",
          ].filter(Boolean)
          return (
            <li
              key={exerciseKey(exercise)}
              className="flex min-h-11 items-center gap-3 px-3 py-1 text-sm"
            >
              <span className="w-5 text-muted-foreground tabular-nums">
                {i + 1}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block font-medium">{name}</span>
                {notes.length > 0 && (
                  <span className="block text-xs text-muted-foreground">
                    {notes.join(". ")}.
                  </span>
                )}
              </span>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Đưa ${name} lên trước`}
                disabled={i === 0}
                onClick={() => swapWithNext(i - 1)}
              >
                <ArrowUpIcon />
              </Button>
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={`Đưa ${name} xuống sau`}
                disabled={i === chosen.length - 1}
                onClick={() => swapWithNext(i)}
              >
                <ArrowDownIcon />
              </Button>
            </li>
          )
        })}
      </ol>
      {warnings.length > 0 && (
        <GroupNote isAlert>
          {warnings.join(" ")} Tài liệu xếp ngược lại, bạn vẫn lưu được.
        </GroupNote>
      )}
    </section>
  )
}
