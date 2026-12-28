// The clinic's days and hours are Vietnam's, wherever the browser is.
const timeZone = "Asia/Ho_Chi_Minh"

/** The clinic's current day, as YYYY-MM-DD. */
export const clinicToday = () =>
  new Intl.DateTimeFormat("en-CA", { timeZone }).format()

/** The time of an instant, such as 09:30. */
export const formatTime = (instant: string) =>
  new Intl.DateTimeFormat("en-GB", { timeZone, timeStyle: "short" }).format(
    new Date(instant)
  )

export const formatMoment = (instant: string) =>
  new Intl.DateTimeFormat("en-GB", {
    timeZone,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(instant))

/** A YYYY-MM-DD day, such as Tuesday 29 December. */
export const formatDay = (day: string) =>
  new Intl.DateTimeFormat("en-GB", {
    timeZone: "UTC",
    weekday: "long",
    day: "numeric",
    month: "long",
  }).format(new Date(day))

/** A YYYY-MM-DD day, such as 29 Dec. */
export const formatShortDay = (day: string) =>
  new Intl.DateTimeFormat("en-GB", {
    timeZone: "UTC",
    day: "numeric",
    month: "short",
  }).format(new Date(day))

export const formatBirthDate = (day: string) =>
  new Intl.DateTimeFormat("en-GB", {
    timeZone: "UTC",
    dateStyle: "medium",
  }).format(new Date(day))

// The parts of a Vietnamese day: sáng, trưa, chiều, tối and khuya. Each lasts
// until its hour, and khuya goes on after midnight until 5.
const lateNight = [
  "Up late, {name}?",
  "Still awake, {name}?",
  "Get some rest soon, {name}",
]
const dayParts = [
  { until: 5, greetings: lateNight },
  {
    until: 11,
    greetings: [
      "Good morning, {name}",
      "Morning, {name}",
      "Have a good day, {name}",
    ],
  },
  {
    until: 13,
    greetings: [
      "Enjoy your lunch, {name}",
      "Time for a break, {name}",
      "Had lunch yet, {name}?",
    ],
  },
  {
    until: 18,
    greetings: [
      "Good afternoon, {name}",
      "Hope your day is going well, {name}",
      "Hello again, {name}",
    ],
  },
  {
    until: 22,
    greetings: [
      "Good evening, {name}",
      "Hope you had a good day, {name}",
      "Have a restful evening, {name}",
    ],
  },
  { until: 24, greetings: lateNight },
]

/** Fits the clinic's time of day. The words change from day to day, not while the page is open. */
export function greeting(name: string, now: number) {
  // Vietnam is always seven hours ahead of UTC.
  const hours = Math.floor(now / 3_600_000) + 7
  const { greetings } = dayParts.find((part) => hours % 24 < part.until)!
  // A night keeps its words after midnight.
  const day = Math.floor((hours - 5) / 24)
  return greetings[day % greetings.length].replace("{name}", () => name)
}

/** How long ago in the clinic's days: today, yesterday, 3 days ago. */
export function formatAge(instant: string) {
  const days =
    (Date.parse(dayOf(instant)) - Date.parse(clinicToday())) / 86_400_000
  return new Intl.RelativeTimeFormat("en", { numeric: "auto" }).format(
    days,
    "day"
  )
}

/** Full years between a YYYY-MM-DD birth date and today at the clinic. */
export function ageOf(birthDate: string) {
  const today = clinicToday()
  const years = Number(today.slice(0, 4)) - Number(birthDate.slice(0, 4))
  return today.slice(5) < birthDate.slice(5) ? years - 1 : years
}

/** The instant of a `datetime-local` value typed at the clinic. */
export const toInstant = (local: string) =>
  new Date(`${local}+07:00`).toISOString()

/** The YYYY-MM-DD day that is so many days later. */
export function addDays(day: string, days: number) {
  const date = new Date(day)
  date.setUTCDate(date.getUTCDate() + days)
  return date.toISOString().slice(0, 10)
}

/** The weekday and the date of an instant, such as Thu and 31 Dec. */
export function formatDateParts(instant: string) {
  const part = (options: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat("en-GB", { timeZone, ...options }).format(
      new Date(instant)
    )
  return {
    weekday: part({ weekday: "short" }),
    date: part({ day: "numeric", month: "short" }),
  }
}

/** The clinic's day of an instant, as YYYY-MM-DD. */
export const dayOf = (instant: string) =>
  new Intl.DateTimeFormat("en-CA", { timeZone }).format(new Date(instant))

/** The Monday of a YYYY-MM-DD day's week. */
export const mondayOf = (day: string) =>
  addDays(day, -((new Date(day).getUTCDay() + 6) % 7))
