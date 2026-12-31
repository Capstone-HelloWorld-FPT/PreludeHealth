import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { addDays, clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ClinicCalendar } from "./clinic-calendar"

const today = clinicToday()
const LIST = `GET /api/clinic-calendar?from=${today}&to=${Number(today.slice(0, 4)) + 1}-12-31`

it("applies one set of hours to the chosen days", async () => {
  const api = stubApi({
    [LIST]: { body: { opening_hours: [], closures: [] } },
    "PUT /api/opening-hours": { status: 204 },
  })
  renderWithClient(<ClinicCalendar />)
  await userEvent.click(
    await screen.findByRole("button", { name: "Sửa giờ mở cửa" })
  )
  for (const day of ["Thứ Tư", "Thứ Năm", "Thứ Sáu", "Chủ nhật"]) {
    await userEvent.click(screen.getByRole("checkbox", { name: day }))
  }
  await userEvent.clear(screen.getByLabelText("Buổi chiều, mở cửa"))
  await userEvent.clear(screen.getByLabelText("Buổi chiều, đóng cửa"))
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  const morning = { half: "morning", opens_at: "07:30", closes_at: "11:30" }
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/opening-hours",
      body: {
        opening_hours: [1, 2, 0].map((weekday) => ({ weekday, ...morning })),
      },
    })
  )
})

it("adds one day off when no last day is given", async () => {
  const api = stubApi({
    [LIST]: { body: { opening_hours: [], closures: [] } },
    "POST /api/clinic-closures": {
      status: 201,
      body: { closed_shifts: 2, to_rebook: 3 },
    },
  })
  renderWithClient(<ClinicCalendar />)
  await userEvent.click(
    await screen.findByRole("button", { name: "Thêm ngày nghỉ" })
  )
  const day = addDays(today, 5)
  await userEvent.type(screen.getByLabelText("Tên ngày nghỉ"), "Tết")
  await userEvent.type(screen.getByLabelText("Từ ngày"), day)
  await userEvent.click(screen.getByRole("button", { name: "Thêm ngày nghỉ" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "POST /api/clinic-closures",
      body: { from: day, to: day, half: "whole", kind: "legal", name: "Tết" },
    })
  )
})
