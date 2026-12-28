import { expect, it } from "vitest"

import { greeting } from "./clinic-time"

const at = (time: string, day = "2026-12-29") =>
  greeting("An", Date.parse(`${day}T${time}:00+07:00`))

it.each([
  ["04:59", /Up late|Still awake|Get some rest/],
  ["05:00", /morning|Have a good day/i],
  ["10:59", /morning|Have a good day/i],
  ["11:00", /lunch|break/],
  ["13:00", /afternoon|going well|Hello again/],
  ["18:00", /evening|had a good day/],
  ["22:00", /Up late|Still awake|Get some rest/],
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
