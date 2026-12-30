// The clinic's days and hours are Vietnam's, wherever the browser is.
const timeZone = "Asia/Ho_Chi_Minh"

/** The clinic's current day, as YYYY-MM-DD. */
export const clinicToday = () =>
  new Intl.DateTimeFormat("en-CA", { timeZone }).format()

/** The time of an instant, such as 09:30. */
export const formatTime = (instant: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone,
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(instant))

export const formatMoment = (instant: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone,
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(new Date(instant))

/** A YYYY-MM-DD day, such as Thứ Ba, 29 tháng 12. */
export const formatDay = (day: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone: "UTC",
    weekday: "long",
    day: "numeric",
    month: "long",
  }).format(new Date(day))

/** A YYYY-MM-DD day, such as 29/12. */
export const formatShortDay = (day: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone: "UTC",
    day: "numeric",
    month: "numeric",
  }).format(new Date(day))

export const formatBirthDate = (day: string) =>
  new Intl.DateTimeFormat("vi-VN", {
    timeZone: "UTC",
    day: "2-digit",
    month: "2-digit",
    year: "numeric",
  }).format(new Date(day))

// The parts of a Vietnamese day: sáng, trưa, chiều, tối and khuya. Each lasts
// until its hour, and khuya goes on after midnight until 5.
const lateNight = [
  "Khuya rồi, {name}",
  "Bạn vẫn thức à, {name}?",
  "Nghỉ ngơi sớm nhé, {name}",
]
const dayParts = [
  { until: 5, greetings: lateNight },
  {
    until: 11,
    greetings: [
      "Chào buổi sáng, {name}",
      "Sáng tốt lành nhé, {name}",
      "Chúc {name} một ngày tốt lành",
    ],
  },
  {
    until: 13,
    greetings: [
      "Chúc {name} ngon miệng",
      "Nghỉ trưa một chút nhé, {name}",
      "{name} đã ăn trưa chưa?",
    ],
  },
  {
    until: 18,
    greetings: [
      "Chào buổi chiều, {name}",
      "Buổi chiều suôn sẻ nhé, {name}",
      "Chào {name}",
    ],
  },
  {
    until: 22,
    greetings: [
      "Chào buổi tối, {name}",
      "Mong {name} đã có một ngày vui",
      "Buổi tối thư thả nhé, {name}",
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

/** How long ago in the clinic's days: hôm nay, hôm qua, 3 ngày trước. */
export function formatAge(instant: string) {
  const days =
    (Date.parse(dayOf(instant)) - Date.parse(clinicToday())) / 86_400_000
  return new Intl.RelativeTimeFormat("vi", { numeric: "auto" }).format(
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

export const nameWithAge = (name: string, birthDate: string | null) =>
  birthDate
    ? `${name}, ${ageOf(birthDate)} tuổi`
    : `${name}, chưa ghi ngày sinh`

export function timeLeft(day: string) {
  const days = (Date.parse(day) - Date.parse(clinicToday())) / 86_400_000
  if (days > 0) return `còn ${days} ngày`
  if (days === 0) return "hôm nay"
  return `đã quá hạn ${-days} ngày`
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

/** The weekday and the date of an instant, such as Th 5 and 31/12. */
export function formatDateParts(instant: string) {
  const part = (options: Intl.DateTimeFormatOptions) =>
    new Intl.DateTimeFormat("vi-VN", { timeZone, ...options }).format(
      new Date(instant)
    )
  return {
    weekday: part({ weekday: "short" }),
    date: part({ day: "numeric", month: "numeric" }),
  }
}

/** The clinic's day of an instant, as YYYY-MM-DD. */
export const dayOf = (instant: string) =>
  new Intl.DateTimeFormat("en-CA", { timeZone }).format(new Date(instant))

/** The Monday of a YYYY-MM-DD day's week. */
export const mondayOf = (day: string) =>
  addDays(day, -((new Date(day).getUTCDay() + 6) % 7))
