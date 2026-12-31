import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { addDays, clinicToday, mondayOf, toInstant } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ShiftsPage } from "./shifts-page"

// Next week, so that no shift is over.
const monday = addDays(mondayOf(clinicToday()), 7)
const at = (time: string) => toInstant(`${monday}T${time}`)

const staff = (id: number, name: string, change: object = {}) => ({
  id,
  full_name: name,
  is_doctor: true,
  skills: [],
  is_registered: true,
  is_collaborator: false,
  hours: [
    { place: "clinic", weekday: 1, starts_at: "08:00", ends_at: "17:00" },
  ],
  ...change,
})

const shift = (id: string, staff_id: number, change: object = {}) => ({
  id,
  staff_id,
  starts_at: at("08:00"),
  ends_at: at("11:00"),
  booked: 0,
  is_confirmed: false,
  has_no_conflict: false,
  ...change,
})

function open(nodes: Array<string>, replies: Parameters<typeof stubApi>[0]) {
  const today = clinicToday()
  const thisMonday = mondayOf(today)
  const week = (path: string, from: string) =>
    `GET /api/${path}?from=${from}&to=${addDays(from, 6)}`
  const calendar = { body: { opening_hours: [], closures: [] } }
  const nobody = { body: { shifts: [], staff: [], availabilities: [] } }
  const api = stubApi({
    "GET /api/auth/me": {
      body: {
        account: {
          id: 7,
          first_name: "Test",
          full_name: "Test User",
          email: "user@example.test",
          email_verified_at: "2026-01-01T00:00:00Z",
        },
      },
    },
    "GET /api/me/roles": {
      body: {
        permissions: nodes.map((node) => ({
          node,
          allowed: true,
          source: { type: "role" },
        })),
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    [week("clinic-calendar", thisMonday)]: calendar,
    [week("clinic-calendar", monday)]: calendar,
    [week("shifts", thisMonday)]: nobody,
    [week("shifts", monday)]: {
      body: {
        staff: [
          staff(1, "Permanent Doctor"),
          staff(2, "Guest Doctor", { is_collaborator: true }),
        ],
        shifts: [shift("a", 1), shift("b", 2)],
        availabilities: [
          {
            id: "f",
            staff_id: 2,
            starts_at: at("08:00"),
            ends_at: at("15:00"),
          },
        ],
      },
    },
    ...replies,
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: ShiftsPage }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

const cell = (name: string, half: string) =>
  screen.findByRole("button", {
    name: new RegExp(`^${name}, thứ hai.*ca ${half}`, "i"),
  })

it("drafts a shift within the hours somebody may work", async () => {
  const api = open(["clinic.shifts.manage"], { "POST /api/shifts": {} })
  await userEvent.click(
    await screen.findByRole("button", { name: /tuần sau/i })
  )
  await userEvent.click(await cell("Guest Doctor", "chiều"))
  // The clinic opens until 17:00, but they are free until 15:00.
  expect(screen.getByLabelText("Từ")).toHaveValue("13:30")
  expect(screen.getByLabelText("Đến")).toHaveValue("15:00")
  await userEvent.click(screen.getByRole("button", { name: "Thêm ca nháp" }))
  await waitFor(() =>
    expect(
      api.requests.find(({ route }) => route === "POST /api/shifts")?.body
    ).toMatchObject({
      staff_id: 2,
      starts_at: at("13:30"),
      ends_at: at("15:00"),
    })
  )
})

it("confirms the week, and says which shift stays a draft", async () => {
  const api = open(["clinic.shifts.manage"], {
    "PUT /api/shifts/confirmations": {
      body: {
        confirmed: ["a"],
        refused: [{ shift_id: "b", message: "Still waiting" }],
      },
    },
  })
  await userEvent.click(
    await screen.findByRole("button", { name: /tuần sau/i })
  )
  await userEvent.click(
    await screen.findByRole("button", { name: "Chốt 2 ca nháp" })
  )
  expect(await screen.findByText(/Guest Doctor.*Still waiting/)).toBeVisible()
  expect(api.requests).toContainEqual({
    route: "PUT /api/shifts/confirmations",
    body: { shift_ids: ["a", "b"] },
  })
})

it("lets a collaborator confirm a shift and offer free time", async () => {
  const today = clinicToday()
  const api = open(["patients.visits.manage"], {
    [`GET /api/me/shifts?from=${today}&to=${addDays(today, 60)}`]: {
      body: {
        is_collaborator: true,
        shifts: [shift("b", 7)],
        availabilities: [],
      },
    },
    "PUT /api/me/shifts/b/no-conflict": { status: 204 },
    "POST /api/me/availabilities": { status: 201 },
  })
  await userEvent.click(
    await screen.findByRole("button", { name: /Xác nhận không trùng giờ/ })
  )
  await waitFor(() =>
    expect(api.count("PUT /api/me/shifts/b/no-conflict")).toBe(1)
  )

  await userEvent.click(screen.getByRole("button", { name: "Gửi giờ rảnh" }))
  const fill = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } })
  fill("Ngày", monday)
  fill("Từ", "08:00")
  fill("Đến", "11:00")
  await userEvent.click(screen.getByRole("button", { name: "Gửi" }))
  await waitFor(() =>
    expect(
      api.requests.find(({ route }) => route === "POST /api/me/availabilities")
        ?.body
    ).toMatchObject({ starts_at: at("08:00"), ends_at: at("11:00") })
  )
  // They have no permission to see everybody's shifts.
  expect(api.requests.some(({ route }) => /\/api\/shifts/.test(route))).toBe(
    false
  )
})
