export type TimelineEntry = {
  title: string
  at: string | null
  sortsAt: string
  lines: Array<string | null | false | undefined>
}

export const afterEverything = "9999-12-31T00:00:00Z"

export function timelineEntry(
  title: string,
  at: string | null,
  lines: TimelineEntry["lines"],
  sortsAt = at ?? afterEverything
): TimelineEntry {
  return { title, at, sortsAt, lines }
}
