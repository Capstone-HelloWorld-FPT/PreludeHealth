import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  Fact,
  FormError,
  Group,
  GroupNote,
  Loaded,
  formatMoment,
  titled,
  limbLabels,
  useChange,
} from "@/features/home"

import { clinicQueries } from "../api/clinic"
import type { Exercise } from "../api/clinic"

export function ExerciseCatalogue() {
  const exercises = useQuery(clinicQueries.exercises())
  return (
    <Group
      title="Duyệt bài tập bác sĩ được dùng"
      count={exercises.data?.filter((it) => it.is_active).length}
    >
      <GroupNote>
        Bác sĩ chỉ có thể dùng những bài tập bạn đã duyệt. Kiểm tra quy tắc của
        từng bài trước khi duyệt.
      </GroupNote>
      <Loaded query={exercises}>
        {(list) => (
          <>
            {list.map((exercise) => (
              <ExerciseRules key={exercise.id} exercise={exercise} />
            ))}
          </>
        )}
      </Loaded>
    </Group>
  )
}

function stateOf(exercise: Exercise) {
  if (!exercise.is_active) {
    return { label: "Chưa duyệt", className: "text-muted-foreground" }
  }
  if (exercise.needs_new_review) {
    return {
      label: "Quy tắc đã đổi, cần duyệt lại",
      className: "text-destructive",
    }
  }
  return { label: "Đang dùng", className: "text-cite" }
}

function ExerciseRules({ exercise }: { exercise: Exercise }) {
  const review = useChange({ success: "Đã lưu." })
  const { is_active: isActive, reviewed_by, reviewed_at } = exercise
  const { reviewed_by_title: reviewerTitle } = exercise
  const state = stateOf(exercise)

  const decide = (body: { approved: boolean; rules_version?: number }) =>
    review.mutate({
      method: "PUT",
      path: `/api/exercises/${exercise.id}/review`,
      body,
    })

  const cell = (rules: Array<string>, column: "locks" | "cautions") => {
    const isBlank = exercise.not_stated.includes(column)
    return rules.join("\n") || (isBlank ? "Tài liệu không ghi" : "–")
  }

  return (
    <details className="text-sm">
      <summary className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-1.5 outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        <span className="min-w-0 flex-1">
          <span className="font-medium">{exercise.name}</span>
          {exercise.procedure_number && (
            <span className="text-muted-foreground">
              {" "}
              · Quy trình {exercise.procedure_number}
            </span>
          )}
        </span>
        <span className={state.className}>{state.label}</span>
      </summary>
      <div className="space-y-4 px-3 pt-1 pb-4">
        <dl className="grid gap-x-6 gap-y-3 sm:grid-cols-3">
          <Fact label="Không được tập khi">
            {cell(exercise.locks, "locks")}
          </Fact>
          <Fact label="Chưa phù hợp khi">
            {exercise.too_early.join("\n") || "–"}
          </Fact>
          <Fact label="Cần thận trọng khi">
            {cell(exercise.cautions, "cautions")}
          </Fact>
          {exercise.prerequisites.length > 0 && (
            <Fact label="Điều kiện cần có trước khi tập">
              {exercise.prerequisites.map((it) => it.name).join("\n")}
            </Fact>
          )}
          {exercise.body_regions.length > 0 && (
            <Fact label="Xét riêng từng vùng cơ thể">
              {exercise.body_regions
                .map((region) => limbLabels[region])
                .join(", ")}
            </Fact>
          )}
          <Fact label="Nguồn tham khảo">{exercise.reference}</Fact>
          {exercise.usual_time && (
            <Fact label="Thời lượng một buổi tập">{exercise.usual_time}</Fact>
          )}
          {reviewed_by && reviewed_at && (
            <Fact label="Người quyết định">
              {titled(reviewed_by.full_name, reviewerTitle)},{" "}
              {formatMoment(reviewed_at)}
            </Fact>
          )}
        </dl>
        <FormError error={review.error} />
        <div className="flex flex-wrap gap-2">
          {(!isActive || exercise.needs_new_review) && (
            <Button
              size="sm"
              disabled={review.isPending}
              onClick={() =>
                decide({
                  approved: true,
                  rules_version: exercise.rules_version,
                })
              }
            >
              {isActive ? "Duyệt lại" : "Duyệt"}
            </Button>
          )}
          {isActive && (
            <Button
              size="sm"
              variant="outline"
              disabled={review.isPending}
              onClick={() => decide({ approved: false })}
            >
              Ngừng sử dụng
            </Button>
          )}
        </div>
      </div>
    </details>
  )
}
