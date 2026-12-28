import { LockIcon, TriangleAlertIcon } from "lucide-react"

import { Fact } from "@/features/home"

import type { RoadmapItem } from "../api/training"

const days = ["Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"]

/** One exercise on a line. It opens to everything the doctor wrote. */
export function ExerciseRow({ item }: { item: RoadmapItem }) {
  return (
    <details className="text-sm">
      <summary className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-1.5 outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        <span className="min-w-0 flex-1 sm:flex sm:items-baseline sm:gap-3">
          <span className="block font-medium sm:shrink-0">{item.name}</span>
          <span className="block truncate text-muted-foreground">
            {item.dose ?? "No dose yet"}
          </span>
        </span>
        {item.group === "caution" && (
          <TriangleAlertIcon
            role="img"
            aria-label="Caution"
            className="size-4 shrink-0 text-destructive"
          />
        )}
        {item.is_locked && (
          <LockIcon
            role="img"
            aria-label="Locked"
            className="size-4 shrink-0 text-destructive"
          />
        )}
        {item.is_home && (
          <span className="shrink-0 text-muted-foreground">Also at home</span>
        )}
      </summary>
      <dl className="grid gap-x-6 gap-y-3 px-3 pt-1 pb-4 sm:grid-cols-3">
        {item.is_locked && (
          <Fact label="Locked">Don&apos;t do this one for now.</Fact>
        )}
        {item.frequency && <Fact label="How often">{item.frequency}</Fact>}
        {item.stop_signs && <Fact label="Stop at">{item.stop_signs}</Fact>}
        {item.safety_note && <Fact label="Safety">{item.safety_note}</Fact>}
        {item.is_home && (
          <Fact label="At home">
            {[
              item.home_days.length === 7
                ? "Every day"
                : item.home_days.map((day) => days[day - 1]).join(", "),
              item.home_times_per_day &&
                `${item.home_times_per_day} times a day`,
            ]
              .filter(Boolean)
              .join(" · ")}
          </Fact>
        )}
        {item.home_support && (
          <Fact label="Who helps at home">{item.home_support}</Fact>
        )}
        {item.home_stop_when && (
          <Fact label="Stop at home when">{item.home_stop_when}</Fact>
        )}
        {item.citations.map((source) => (
          <Fact
            key={source.passage_id}
            label={`${source.document_number}${source.page ? `, page ${source.page}` : ""}`}
          >
            {source.heading}
          </Fact>
        ))}
      </dl>
    </details>
  )
}
