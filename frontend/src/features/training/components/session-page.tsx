import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  Choice,
  Fact,
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  ReportButton,
  TextField,
  WorkPage,
  formatMoment,
  resultLabels,
  useChange,
} from "@/features/home"
import type { ExerciseResult } from "@/features/home"

import { trainingQueries } from "../api/training"
import type { SessionWork } from "../api/training"
import { ExerciseRow } from "./exercise-row"

/** One therapy session: what to do, then how it went. */
export function SessionPage({ sessionId }: { sessionId: string }) {
  return (
    <WorkPage
      title="Therapy session"
      needs={["patients.roadmaps.view", "patients.roadmaps.view_all"]}
    >
      {({ nodes }) => (
        <Session
          sessionId={sessionId}
          mayReport={nodes.includes("patients.therapy_sessions.record")}
        />
      )}
    </WorkPage>
  )
}

function Session({
  sessionId,
  mayReport,
}: {
  sessionId: string
  mayReport: boolean
}) {
  const query = useQuery(trainingQueries.session(sessionId))
  return (
    <div className="mt-6">
      <Loaded query={query}>
        {(session) => (
          <>
            <div className="flex flex-wrap items-center gap-3 px-3">
              <div className="mr-auto">
                <h2 className="text-xl font-semibold">
                  <Link
                    to="/patients/$patientId"
                    params={{ patientId: session.patient.id }}
                    className="hover:underline"
                  >
                    {session.patient.full_name}
                  </Link>
                </h2>
                <p className="text-sm text-muted-foreground">
                  {formatMoment(session.starts_at)}
                  {session.is_assessment_only && " · Assessment only"}
                </p>
              </div>
              {mayReport && <ReportButton episodeId={session.episode_id} />}
            </div>
            <Work session={session} />
          </>
        )}
      </Loaded>
    </div>
  )
}

function Work({ session }: { session: SessionWork }) {
  const isOver = session.status === "recorded" || session.status === "not_done"
  if (isOver) return <Outcome session={session} />

  return (
    <>
      {session.blocked && !session.is_assessment_only && (
        <div className="mt-4">
          <GroupNote isAlert>{session.blocked}</GroupNote>
        </div>
      )}
      {!session.is_assessment_only && (
        <Group title="Exercises" count={session.exercises.length}>
          {session.exercises.length === 0 && (
            <GroupNote>
              The roadmap has no exercise for this kind of therapy.
            </GroupNote>
          )}
          {session.exercises.map((item) => (
            <ExerciseRow key={item.id} item={item} />
          ))}
        </Group>
      )}
      {session.may_record ? (
        <RecordForm session={session} />
      ) : (
        <div className="mt-4">
          <GroupNote>
            {session.status === "booked"
              ? "Check the patient in to record this session."
              : "Only its therapist records this session."}
          </GroupNote>
        </div>
      )}
    </>
  )
}

function RecordForm({ session }: { session: SessionWork }) {
  const id = useId()
  const [vitals, setVitals] = useState({
    systolic: "",
    diastolic: "",
    pulse: "",
  })
  const [results, setResults] = useState<
    Record<string, { result?: ExerciseResult; reason?: string }>
  >({})
  const [note, setNote] = useState("")
  const save = useChange({ success: "Session saved." })
  // What may not be done can still be written down as not done.
  const trains = !session.is_assessment_only && session.exercises.length > 0
  const number = (value: string) => (value ? Number(value) : undefined)
  const change = (item: string, part: (typeof results)[string]) =>
    setResults({ ...results, [item]: { ...results[item], ...part } })

  return (
    <form
      aria-label="Record the session"
      onSubmit={(event) => {
        event.preventDefault()
        save.mutate({
          method: "PUT",
          path: `/api/therapy-sessions/${session.id}/record`,
          body: {
            systolic: number(vitals.systolic),
            diastolic: number(vitals.diastolic),
            pulse: number(vitals.pulse),
            results: trains
              ? Object.entries(results).flatMap(([item, it]) =>
                  it.result
                    ? [
                        {
                          item_id: item,
                          result: it.result,
                          reason: it.result === "done" ? undefined : it.reason,
                        },
                      ]
                    : []
                )
              : [],
            note: note.trim() || undefined,
          },
        })
      }}
    >
      <Group title="Before you start">
        <div className="grid grid-cols-3 gap-4 px-3 py-2">
          {(
            [
              ["systolic", "Systolic, mmHg", 40, 300],
              ["diastolic", "Diastolic, mmHg", 20, 200],
              ["pulse", "Pulse a minute", 20, 250],
            ] as const
          ).map(([name, label, min, max]) => (
            <Labelled key={name} label={label} htmlFor={`${id}-${name}`}>
              <Input
                id={`${id}-${name}`}
                type="number"
                min={min}
                max={max}
                value={vitals[name]}
                onChange={(event) =>
                  setVitals({ ...vitals, [name]: event.target.value })
                }
              />
            </Labelled>
          ))}
        </div>
      </Group>
      <Group title="How it went">
        {trains &&
          session.exercises.map((item) => {
            const { result, reason = "" } = results[item.id] ?? {}
            return (
              <div key={item.id}>
                <Choice
                  label={item.name}
                  required
                  options={resultLabels}
                  value={result ?? null}
                  onChange={(value) => change(item.id, { result: value })}
                />
                {result && result !== "done" && (
                  <div className="px-3 pb-2">
                    <Input
                      aria-label={`Why ${item.name} wasn't done in full`}
                      placeholder="Why?"
                      required
                      maxLength={500}
                      value={reason}
                      onChange={(event) =>
                        change(item.id, { reason: event.target.value })
                      }
                    />
                  </div>
                )}
              </div>
            )
          })}
        <div className="px-3 py-2">
          <TextField
            label={trains ? "Note (optional)" : "What you found"}
            value={note}
            onChange={setNote}
          />
        </div>
      </Group>
      <div className="mt-4 space-y-4 px-3">
        <FormError error={save.error} />
        <div className="flex justify-end">
          <Button type="submit" disabled={save.isPending}>
            Save and finish
          </Button>
        </div>
      </div>
    </form>
  )
}

function Outcome({ session }: { session: SessionWork }) {
  const { systolic, diastolic, pulse, note, results } = session
  return (
    <Group title="How it went">
      <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
        {systolic !== null && (
          <Fact label="Blood pressure">
            {systolic}/{diastolic}
          </Fact>
        )}
        {pulse !== null && <Fact label="Pulse">{pulse}</Fact>}
        {results.map((it) => (
          <Fact key={it.id} label={it.name}>
            {[resultLabels[it.result], it.reason].filter(Boolean).join(": ")}
          </Fact>
        ))}
        {note && <Fact label="Note">{note}</Fact>}
      </dl>
    </Group>
  )
}
