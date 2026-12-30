import type { Title } from "./types"

const before: Record<Exclude<Title, "second_approver">, string> = {
  head: "Trưởng khoa",
  doctor: "Bác sĩ",
  therapist: "Kỹ thuật viên",
  reception: "Lễ tân",
  admin: "Quản trị",
}

export function titled(name: string, title: Title | null | undefined) {
  if (!title) return name
  if (title === "second_approver") {
    return `${name} (người được giao trả lời thay)`
  }
  return `${before[title]} ${name}`
}
