import { formatBirthDate, formatMoment } from "../clinic-time"
import type { TimelineEntry } from "../timeline"

export function Timeline({
  label,
  entries,
}: {
  label: string
  entries: Array<TimelineEntry>
}) {
  const oldestFirst = [...entries].sort(
    (first, second) => Date.parse(first.sortsAt) - Date.parse(second.sortsAt)
  )

  return (
    <ol aria-label={label} className="space-y-3 border-l pl-4">
      {oldestFirst.map(({ title, at, day, lines }) => (
        <li key={title}>
          <p className="font-medium">{title}</p>
          {(day || at) && (
            <p className="text-xs text-muted-foreground">
              {day ? formatBirthDate(day) : formatMoment(at!)}
            </p>
          )}
          {lines.filter(Boolean).map((line) => (
            <p key={String(line)} className="whitespace-pre-wrap">
              {line}
            </p>
          ))}
        </li>
      ))}
    </ol>
  )
}
