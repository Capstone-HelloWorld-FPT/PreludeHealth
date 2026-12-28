import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { CheckIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"

import { homeQueries, useChange } from "../api/home"
import type { HomeExercise, MyExercises } from "../types"
import { Group, GroupNote } from "./group"
import { Fact, FormError, TextField } from "./tasks/parts"
import { ReportButton } from "./unwell"

const notes: Record<Exclude<MyExercises["state"], "active">, string> = {
  none: "Your doctor hasn't given you exercises yet.",
  not_agreed:
    "Your doctor has a plan for you. They explain it, and you sign, before you start.",
  paused: "Your exercises are paused. Please wait for your doctor.",
  alert:
    "Don't exercise for now. Your doctor has to look at what you reported first.",
}

/** What the patient does at home today. */
export function HomeExercises() {
  const { data, isPending, refetch } = useQuery(homeQueries.myExercises())

  if (isPending) return <Skeleton className="mt-8 h-24 w-full" />
  if (!data) {
    return (
      <Group title="Exercises at home">
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={() => void refetch()}>
              Try again
            </Button>
          }
        >
          Your exercises can&apos;t be shown right now.
        </GroupNote>
      </Group>
    )
  }
  if (!data.episode_id) return null

  const today = data.exercises.filter((it) => it.is_today)
  return (
    <Group
      title="Exercises at home"
      count={data.state === "active" ? today.length : undefined}
      actions={<ReportButton episodeId={data.episode_id} />}
    >
      {data.state !== "active" ? (
        <GroupNote>{notes[data.state]}</GroupNote>
      ) : today.length === 0 ? (
        <GroupNote>No exercises today.</GroupNote>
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
  const save = useChange({ success: "Saved." })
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
            {done} of {times}
          </span>
        </summary>
        {/* The clinic adds its own animation here. */}
        <p className="mt-3 flex aspect-video max-w-sm items-center justify-center rounded-lg bg-muted/70 px-4 text-center text-muted-foreground">
          The instructions come later. Do it the way your therapist showed you.
        </p>
        <dl className="mt-3 grid gap-3 sm:grid-cols-2">
          {exercise.stop_signs && (
            <Fact label="Stop at">{exercise.stop_signs}</Fact>
          )}
          {exercise.stop_when && (
            <Fact label="Stop when">{exercise.stop_when}</Fact>
          )}
          {exercise.support && (
            <Fact label="Who helps">{exercise.support}</Fact>
          )}
          {exercise.safety_note && (
            <Fact label="Stay safe">{exercise.safety_note}</Fact>
          )}
        </dl>
      </details>
      {done < times && (
        <div className="mt-3 space-y-3">
          {isStuck ? (
            <>
              <TextField
                label="What got in the way? (optional)"
                value={reason}
                onChange={setReason}
              />
              <div className="flex flex-wrap gap-2">
                <Button
                  disabled={save.isPending}
                  onClick={() => record("partial")}
                >
                  I did some
                </Button>
                <Button
                  variant="outline"
                  disabled={save.isPending}
                  onClick={() => record("not_done")}
                >
                  I didn&apos;t do it
                </Button>
                <Button variant="ghost" onClick={() => setIsStuck(false)}>
                  Back
                </Button>
              </div>
            </>
          ) : (
            <div className="flex flex-wrap gap-2">
              <Button disabled={save.isPending} onClick={() => record("done")}>
                <CheckIcon aria-hidden />
                Done
              </Button>
              <Button variant="ghost" onClick={() => setIsStuck(true)}>
                Not quite
              </Button>
            </div>
          )}
          <FormError error={save.error} />
        </div>
      )}
    </li>
  )
}
