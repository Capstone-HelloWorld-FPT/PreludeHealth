import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { CheckIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

import { homeQueries, useChange } from "../api/home"
import type { HomeExercise, MyExercises } from "../types"
import { Group, GroupNote } from "./group"
import { Fact, FormError, TextField } from "./tasks/parts"
import { ReportButton } from "./unwell"

const notes: Record<
  Exclude<MyExercises["state"], "active">,
  { title: string; description?: string }
> = {
  none: { title: "Bác sĩ chưa giao bài tập cho bạn" },
  not_agreed: {
    title: "Bác sĩ đã lập lộ trình cho bạn",
    description:
      "Bác sĩ sẽ giải thích và bạn ký đồng ý điều trị trước khi bắt đầu.",
  },
  no_address: {
    title: "Thiếu địa chỉ nơi tập",
    description:
      "Phòng khám cần bổ sung địa chỉ nơi bạn tập trước khi hiện bài.",
  },
  paused: {
    title: "Bài tập của bạn đang tạm dừng",
    description: "Bạn chờ hướng dẫn của bác sĩ nhé.",
  },
  alert: {
    title: "Tạm ngừng tập lúc này",
    description: "Bác sĩ cần xem lại thông tin bạn đã báo trước.",
  },
}

/** What the patient does at home today. */
export function HomeExercises() {
  const { data, isPending, refetch } = useQuery(homeQueries.myExercises())

  if (isPending) return <Skeleton className="mt-8 h-24 w-full" />
  if (!data) {
    return (
      <Group title="Bài tập tại nhà">
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Thử lại
            </Button>
          }
        >
          Hiện chưa thể hiển thị bài tập của bạn.
        </GroupNote>
      </Group>
    )
  }
  if (!data.episode_id) return null

  const today = data.exercises.filter((it) => it.is_today)
  return (
    <Group
      title="Bài tập tại nhà"
      count={data.state === "active" ? today.length : undefined}
      actions={<ReportButton episodeId={data.episode_id} />}
    >
      {data.state !== "active" ? (
        <EmptyState {...notes[data.state]} />
      ) : today.length === 0 ? (
        <EmptyState title="Hôm nay không có bài tập" />
      ) : (
        <ul className="divide-y">
          {today.map((exercise) => (
            // A new form for each time of the day.
            <Exercise
              key={`${exercise.id}-${exercise.done_today}`}
              exercise={exercise}
            />
          ))}
        </ul>
      )}
    </Group>
  )
}

function Exercise({ exercise }: { exercise: HomeExercise }) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [isStuck, setIsStuck] = useState(false)
  const [reason, setReason] = useState("")
  const save = useChange({ success: "Đã lưu." })
  const { done_today: done, times_per_day: times } = exercise
  const record = (result: "done" | "partial" | "not_done") =>
    save.mutate({
      method: "POST",
      path: `/api/me/exercises/${exercise.id}/results`,
      body: {
        client_key: clientKey,
        result,
        reason: reason.trim() || undefined,
      },
    })

  return (
    <li className="px-3 py-4 text-sm">
      <details>
        <summary className="flex cursor-pointer items-center gap-3 rounded-sm outline-none focus-visible:ring-3 focus-visible:ring-ring/50">
          <span className="min-w-0 flex-1">
            <span className="block font-medium">{exercise.name}</span>
            <span className="block text-muted-foreground">
              {[exercise.dose, exercise.frequency].filter(Boolean).join(" · ")}
            </span>
          </span>
          <span className="shrink-0 text-muted-foreground tabular-nums">
            {done}/{times}
          </span>
        </summary>
        {/* The clinic adds its own animation here. */}
        <p className="mt-3 flex aspect-video max-w-sm items-center justify-center rounded-lg bg-muted/70 px-4 text-center text-muted-foreground">
          Hướng dẫn minh họa sẽ được bổ sung sau. Bạn tập theo cách kỹ thuật
          viên đã hướng dẫn nhé.
        </p>
        <dl className="mt-3 grid gap-3 sm:grid-cols-2">
          {exercise.stop_signs && (
            <Fact label="Dừng khi có dấu hiệu">{exercise.stop_signs}</Fact>
          )}
          {exercise.stop_when && (
            <Fact label="Dừng khi">{exercise.stop_when}</Fact>
          )}
          {exercise.support && (
            <Fact label="Người hỗ trợ">{exercise.support}</Fact>
          )}
          {exercise.safety_note && (
            <Fact label="Lưu ý an toàn">{exercise.safety_note}</Fact>
          )}
        </dl>
      </details>
      {done < times && (
        <div className="mt-3 space-y-3">
          {isStuck ? (
            <>
              <TextField
                label="Có khó khăn gì không? (không bắt buộc)"
                value={reason}
                onChange={setReason}
              />
              <div className="flex flex-wrap gap-2">
                <Button
                  disabled={save.isPending}
                  onClick={() => record("partial")}
                >
                  Tập một phần
                </Button>
                <Button
                  variant="outline"
                  disabled={save.isPending}
                  onClick={() => record("not_done")}
                >
                  Chưa tập
                </Button>
                <Button variant="ghost" onClick={() => setIsStuck(false)}>
                  Quay lại
                </Button>
              </div>
            </>
          ) : (
            <div className="flex flex-wrap gap-2">
              <Button disabled={save.isPending} onClick={() => record("done")}>
                <CheckIcon aria-hidden />
                Đã tập
              </Button>
              <Button variant="ghost" onClick={() => setIsStuck(true)}>
                Chưa trọn vẹn
              </Button>
            </div>
          )}
          <FormError error={save.error} />
        </div>
      )}
    </li>
  )
}
