import type { BiologicalSex } from "./types"

export const biologicalSexOptions: Array<{
  value: BiologicalSex
  label: string
}> = [
  { value: "female", label: "Nữ" },
  { value: "male", label: "Nam" },
  { value: "intersex", label: "Liên giới tính" },
]

/** Today as YYYY-MM-DD in the user's own timezone, as a date input reads it. */
export function today() {
  const now = new Date()
  const offset = now.getTimezoneOffset() * 60_000
  return new Date(now.getTime() - offset).toISOString().slice(0, 10)
}
