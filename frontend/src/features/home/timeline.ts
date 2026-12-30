export type TimelineEntry = {
  title: string
  at: string | null
  day?: string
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

export function sendingEntry(
  title: string,
  sending: { isAtTheClinic: boolean; receivedOn: string; typedAt: string },
  lines: TimelineEntry["lines"]
): TimelineEntry {
  const { isAtTheClinic, receivedOn, typedAt } = sending
  if (!isAtTheClinic) return timelineEntry(title, typedAt, lines)
  const sortsAt = `${receivedOn}T00:00:00+07:00`
  return { title, at: null, day: receivedOn, sortsAt, lines }
}
