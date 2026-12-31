import type { PracticeHours } from "../../api/management"

/** The same hours on several weekdays, as people enter and read them. */
export type HoursGroup = Omit<PracticeHours, "weekday"> & {
  weekdays: Array<number>
}

/** From 1, Monday, to 7, Sunday. */
export const weekdayLabels: Record<number, string> = {
  1: "T2",
  2: "T3",
  3: "T4",
  4: "T5",
  5: "T6",
  6: "T7",
  7: "CN",
}

export function groupHours(hours: Array<PracticeHours>) {
  const groups = new Map<string, HoursGroup>()
  for (const { weekday, ...rest } of hours) {
    const key = `${rest.place} ${rest.starts_at} ${rest.ends_at}`
    const group = groups.get(key)
    if (group) group.weekdays.push(weekday)
    else groups.set(key, { ...rest, weekdays: [weekday] })
  }
  return [...groups.values()]
}

export const ungroupHours = (groups: Array<HoursGroup>): Array<PracticeHours> =>
  groups.flatMap(({ weekdays, place, starts_at, ends_at }) =>
    weekdays.map((weekday) => ({ place, weekday, starts_at, ends_at }))
  )
