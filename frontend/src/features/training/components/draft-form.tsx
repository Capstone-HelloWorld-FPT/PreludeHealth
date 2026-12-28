import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  FormError,
  GroupNote,
  Labelled,
  Loaded,
  TextField,
  useChange,
} from "@/features/home"
import { cn } from "@/lib/utils"

import { trainingQueries } from "../api/training"
import type { Citation, ExerciseOption, RoadmapItem } from "../api/training"

const groupLabels: Record<ExerciseOption["group"], string> = {
  suitable: "Suits them",
  caution: "Needs caution",
  missing_data: "Not examined enough",
  not_yet: "Too early",
  locked: "Not safe",
}
const days = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]

type Entry = {
  techniqueId: string
  dose: string
  frequency: string
  stopSigns: string
  safetyNote: string
  isHome: boolean
  days: Array<number>
  times: string
  support: string
  stopWhen: string
  sources: Array<number>
}

const toEntry = (techniqueId: string, item?: RoadmapItem): Entry => ({
  techniqueId,
  dose: item?.dose ?? "",
  frequency: item?.frequency ?? "",
  stopSigns: item?.stop_signs ?? "",
  safetyNote: item?.safety_note ?? "",
  isHome: item?.is_home ?? false,
  days: item?.home_days.length ? item.home_days : [1, 2, 3, 4, 5, 6, 7],
  times: String(item?.home_times_per_day ?? 2),
  support: item?.home_support ?? "",
  stopWhen: item?.home_stop_when ?? "",
  sources: item?.citations.map((it) => it.passage_id) ?? [],
})

/**
 * Chooses the exercises of a draft. `last` is what it starts from: the draft
 * itself, or the roadmap in use.
 */
export function DraftForm(props: {
  episodeId: string
  draftId?: string
  last: Array<RoadmapItem>
  onClose: () => void
}) {
  const options = useQuery(trainingQueries.options(props.episodeId))
  return (
    <Loaded query={options}>
      {({ blocked, options: list }) =>
        blocked || list.length === 0 ? (
          <GroupNote
            action={
              <Button variant="outline" size="sm" onClick={props.onClose}>
                Back
              </Button>
            }
          >
            {blocked ??
              "The clinic hasn't approved any exercise yet. Its head does that under Clinic."}
          </GroupNote>
        ) : (
          <Exercises {...props} options={list} />
        )
      }
    </Loaded>
  )
}

function Exercises({
  episodeId,
  draftId,
  last,
  options,
  onClose,
}: {
  episodeId: string
  draftId?: string
  last: Array<RoadmapItem>
  options: Array<ExerciseOption>
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const mayUse = (id: string) =>
    options.some(
      (it) =>
        it.technique_id === id &&
        (it.group === "suitable" || it.group === "caution")
    )
  const [entries, setEntries] = useState(() =>
    last
      .filter((it) => mayUse(it.technique_id))
      .map((it) => toEntry(it.technique_id, it))
  )
  const [searched, setSearched] = useState<Array<string>>([])
  const sources = useQuery({
    ...trainingQueries.sources(episodeId, searched),
    enabled: searched.length > 0,
  })
  const save = useChange({ success: "Draft saved.", onDone: onClose })
  const change = (techniqueId: string, part: Partial<Entry>) =>
    setEntries(
      entries.map((it) =>
        it.techniqueId === techniqueId ? { ...it, ...part } : it
      )
    )

  return (
    <form
      aria-label="Draft of a roadmap"
      onSubmit={(event) => {
        event.preventDefault()
        const items = entries.map((it) => ({
          technique_id: it.techniqueId,
          dose: it.dose,
          frequency: it.frequency,
          stop_signs: it.stopSigns,
          safety_note: it.safetyNote,
          is_home: it.isHome,
          ...(it.isHome && {
            home_days: it.days,
            home_times_per_day: Number(it.times) || undefined,
            home_support: it.support,
            home_stop_when: it.stopWhen,
          }),
          passage_ids: it.sources,
        }))
        save.mutate(
          draftId
            ? {
                method: "PUT",
                path: `/api/roadmap-versions/${draftId}/items`,
                body: { items },
              }
            : {
                method: "POST",
                path: `/api/episodes/${episodeId}/roadmap-drafts`,
                body: { client_key: clientKey, items },
              }
        )
      }}
    >
      <ul className="divide-y">
        {options.map((option) => {
          const { technique_id: techniqueId } = option
          const entry = entries.find((it) => it.techniqueId === techniqueId)
          const known =
            last.find((it) => it.technique_id === techniqueId)?.citations ?? []
          const found =
            sources.data?.find((it) => it.technique_id === techniqueId)
              ?.citations ?? []
          return (
            <li key={techniqueId} className="py-1">
              <OptionRow
                option={option}
                isAllowed={mayUse(techniqueId)}
                isChosen={entry !== undefined}
                onChoose={(isChosen) =>
                  setEntries(
                    isChosen
                      ? [...entries, toEntry(techniqueId)]
                      : entries.filter((it) => it.techniqueId !== techniqueId)
                  )
                }
              />
              {entry && (
                <EntryFields
                  entry={entry}
                  option={option}
                  sources={[
                    ...known,
                    ...found.filter((it) =>
                      known.every((old) => old.passage_id !== it.passage_id)
                    ),
                  ]}
                  hasSearched={
                    sources.isSuccess && searched.includes(techniqueId)
                  }
                  onChange={(part) => change(techniqueId, part)}
                />
              )}
            </li>
          )
        })}
      </ul>
      <div className="mt-4 space-y-4 px-3">
        <FormError error={save.error ?? sources.error} />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="outline"
            className="mr-auto"
            disabled={entries.length === 0 || sources.isFetching}
            onClick={() => setSearched(entries.map((it) => it.techniqueId))}
          >
            {sources.isFetching ? "Searching…" : "Find sources"}
          </Button>
          <Button variant="outline" onClick={onClose}>
            Cancel
          </Button>
          <Button
            type="submit"
            disabled={save.isPending || entries.length === 0}
          >
            Save draft
          </Button>
        </div>
      </div>
    </form>
  )
}

function OptionRow({
  option,
  isAllowed,
  isChosen,
  onChoose,
}: {
  option: ExerciseOption
  isAllowed: boolean
  isChosen: boolean
  onChoose: (isChosen: boolean) => void
}) {
  return (
    <label
      className={cn(
        "flex min-h-11 items-center gap-3 rounded-lg px-3 py-1.5 text-sm",
        isAllowed ? "cursor-pointer hover:bg-muted/50" : "text-muted-foreground"
      )}
    >
      <Checkbox
        checked={isChosen}
        disabled={!isAllowed}
        onCheckedChange={onChoose}
      />
      <span className="min-w-0 flex-1">
        <span className="block font-medium">{option.name}</span>
        {option.reasons.length > 0 && (
          <span className="block text-muted-foreground">
            {option.reasons.join(". ")}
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

function EntryFields({
  entry,
  option,
  sources,
  hasSearched,
  onChange,
}: {
  entry: Entry
  option: ExerciseOption
  sources: Array<Citation>
  hasSearched: boolean
  onChange: (part: Partial<Entry>) => void
}) {
  const id = useId()
  const text = (name: "dose" | "frequency" | "times") => ({
    id: `${id}-${name}`,
    value: entry[name],
    onChange: (event: { target: { value: string } }) =>
      onChange({ [name]: event.target.value }),
  })

  return (
    <div className="grid gap-4 px-3 pt-1 pb-4 sm:grid-cols-2 sm:pl-10">
      <Labelled
        label="Dose"
        htmlFor={`${id}-dose`}
        hint={`${option.reference} gives ${option.usual_time} for a session.`}
      >
        <Input {...text("dose")} maxLength={500} />
      </Labelled>
      <Labelled label="How often" htmlFor={`${id}-frequency`}>
        <Input {...text("frequency")} maxLength={200} />
      </Labelled>
      <TextField
        label="Stop at"
        value={entry.stopSigns}
        onChange={(stopSigns) => onChange({ stopSigns })}
      />
      <TextField
        label={
          option.group === "caution"
            ? "Why and how it stays safe"
            : "Safety note (optional)"
        }
        value={entry.safetyNote}
        onChange={(safetyNote) => onChange({ safetyNote })}
      />
      <label className="flex cursor-pointer items-center gap-3 px-1 text-sm sm:col-span-2">
        <Checkbox
          checked={entry.isHome}
          onCheckedChange={(isHome) => onChange({ isHome })}
        />
        Also at home
      </label>
      {entry.isHome && (
        <>
          <fieldset>
            <legend className="px-1 text-xs text-muted-foreground">Days</legend>
            <div className="mt-1 flex flex-wrap gap-1">
              {days.map((name, i) => {
                const isOn = entry.days.includes(i + 1)
                return (
                  <Button
                    key={name}
                    size="sm"
                    variant={isOn ? "default" : "outline"}
                    aria-pressed={isOn}
                    onClick={() =>
                      onChange({
                        days: isOn
                          ? entry.days.filter((day) => day !== i + 1)
                          : [...entry.days, i + 1],
                      })
                    }
                  >
                    {name}
                  </Button>
                )
              })}
            </div>
          </fieldset>
          <Labelled label="Times a day" htmlFor={`${id}-times`}>
            <Input {...text("times")} type="number" required min={1} max={10} />
          </Labelled>
          <TextField
            label="Who helps at home"
            value={entry.support}
            onChange={(support) => onChange({ support })}
          />
          <TextField
            label="Stop at home when"
            value={entry.stopWhen}
            onChange={(stopWhen) => onChange({ stopWhen })}
          />
        </>
      )}
      {(sources.length > 0 || hasSearched) && (
        <fieldset className="text-sm sm:col-span-2">
          <legend className="px-1 text-xs text-muted-foreground">
            Sources
          </legend>
          {sources.length === 0 ? (
            <p className="px-1 text-muted-foreground">
              The library has no passage about it.
            </p>
          ) : (
            <ul>
              {sources.map((source) => (
                <li key={source.passage_id}>
                  <label className="flex cursor-pointer gap-3 rounded-lg px-1 py-2 hover:bg-muted/50">
                    <Checkbox
                      className="mt-0.5"
                      checked={entry.sources.includes(source.passage_id)}
                      onCheckedChange={(isUsed) =>
                        onChange({
                          sources: isUsed
                            ? [...entry.sources, source.passage_id]
                            : entry.sources.filter(
                                (it) => it !== source.passage_id
                              ),
                        })
                      }
                    />
                    <span className="min-w-0">
                      <span className="block font-medium">
                        {source.document_number}
                        {source.page && `, page ${source.page}`}
                      </span>
                      <span className="line-clamp-3 text-muted-foreground">
                        {source.quote}
                      </span>
                    </span>
                  </label>
                </li>
              ))}
            </ul>
          )}
        </fieldset>
      )}
    </div>
  )
}
