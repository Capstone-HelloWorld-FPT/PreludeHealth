import { expect, it } from "vitest"

import { greeting } from "./clinic-time"

const at = (time: string, day = "2026-12-29") =>
  greeting("An", Date.parse(`${day}T${time}:00+07:00`))

it.each([
  ["04:59", /Khuya rồi|vẫn thức|Nghỉ ngơi sớm/],
  ["05:00", /buổi sáng|Sáng tốt lành|ngày tốt lành/],
  ["10:59", /buổi sáng|Sáng tốt lành|ngày tốt lành/],
  ["11:00", /ngon miệng|Nghỉ trưa|ăn trưa/],
  ["13:00", /buổi chiều|suôn sẻ|Chào An/],
  ["18:00", /buổi tối|ngày vui|thư thả/],
  ["22:00", /Khuya rồi|vẫn thức|Nghỉ ngơi sớm/],
])("greets for the Vietnamese part of the day at %s", (time, words) => {
  for (const day of ["2026-12-29", "2026-12-30", "2026-12-31"]) {
    expect(at(time, day)).toMatch(words)
    expect(at(time, day)).toContain("An")
  }
})

it("changes its words by day, but not in the middle of a night", () => {
  expect(at("08:00", "2026-12-30")).not.toBe(at("08:00", "2026-12-29"))
  expect(at("01:00", "2026-12-30")).toBe(at("23:00", "2026-12-29"))
})
