import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { addDays, clinicToday, mondayOf } from "../clinic-time"
import { HomePage } from "./home-page"

const today = clinicToday()
const VISITS = `GET /api/visits?from=${today}&to=${today}&limit=100`
const SESSIONS = `GET /api/therapy-sessions?from=${today}&to=${today}&limit=100`
const monday = mondayOf(today)
const week = `from=${monday}&to=${addDays(monday, 6)}&limit=100`
const WEEK_VISITS = `GET /api/visits?${week}`
const WEEK_SESSIONS = `GET /api/therapy-sessions?${week}`
const PROPOSALS = "GET /api/proposals?status=pending&limit=100"

const visit = (id: string, patient: string, time: string | null) => ({
  id,
  patient: { id: `patient-${id}`, full_name: patient, date_of_birth: null },
  doctor: { id: 1, full_name: "Doctor One" },
  covering_doctor: null,
  kind: "first",
  patient_choice: null,
  ends_at: null,
  status: time ? "booked" : "planned",
  starts_at: time && `${today}T${time}:00+07:00`,
})

const proposal = {
  id: "proposal",
  patient: { id: "p", full_name: "Proposed Patient", date_of_birth: null },
  kind: "roadmap_change",
  target_stage: null,
  changes: [
    {
      action: "remove",
      technique_id: "lift",
      body_region: "right_arm",
      name: "Lifting, right arm",
    },
    {
      action: "add",
      technique_id: "lift",
      body_region: "right_leg",
      name: "Lifting, right leg",
    },
  ],
  is_for_earlier_version: false,
  reason: "Too easy",
  sent_by: { id: 3, full_name: "Therapist Three" },
  created_at: "2026-01-01T00:00:00Z",
}
const proposals = {
  body: { proposals: [proposal], next_cursor: null },
}

const account = {
  id: 7,
  first_name: "Test",
  last_name: "User",
  full_name: "Test User",
  email: "user@example.test",
  email_verified_at: "2026-01-01T00:00:00Z",
}

function open(
  permissions: Array<string>,
  replies: Parameters<typeof stubApi>[0] = {},
  source = "role"
) {
  const api = stubApi({
    "GET /api/auth/me": { body: { account } },
    "GET /api/me/roles": {
      body: {
        permissions: [
          ...permissions.map((node) => ({
            node,
            allowed: true,
            source: { type: source },
          })),
          { node: "roles.view", allowed: false, source: null },
        ],
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    "GET /api/alerts": { body: { alerts: [] } },
    [SESSIONS]: { body: { sessions: [], next_cursor: null } },
    [WEEK_SESSIONS]: { body: { sessions: [], next_cursor: null } },
    "GET /api/call-tasks?limit=100": {
      body: { call_tasks: [], next_cursor: null },
    },
    ...replies,
  })
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/home",
        component: HomePage,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/chat",
        component: () => "The chat",
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/home"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return { api, router }
}

it("lists every page of today's visits by time, and checks a patient in", async () => {
  const checkIn = "PUT /api/visits/b/check-in"
  const { api } = open(["appointments.manage"], {
    [VISITS]: {
      body: {
        visits: [visit("a", "Late Patient", "14:00"), visit("p", "Week", null)],
        next_cursor: "a",
      },
    },
    [`${VISITS}&cursor=a`]: {
      body: {
        visits: [visit("b", "Early Patient", "08:00")],
        next_cursor: null,
      },
    },
    [checkIn]: {},
  })

  await screen.findByText("Early Patient")
  expect(
    screen
      .getAllByRole("button", { name: /^Tiếp nhận/ })
      .map((b) => b.ariaLabel)
  ).toEqual(["Tiếp nhận Early Patient", "Tiếp nhận Late Patient"])
  expect(screen.queryByText("Week")).not.toBeInTheDocument()

  await userEvent.click(
    screen.getByRole("button", { name: "Tiếp nhận Early Patient" })
  )
  await waitFor(() => expect(api.count(VISITS)).toBe(2))
  expect(api.count(checkIn)).toBe(1)
})

it("shows a doctor their visits without check-in", async () => {
  open(["patients.visits.manage"], {
    [WEEK_VISITS]: {
      body: { visits: [visit("a", "A Patient", "08:00")], next_cursor: null },
    },
  })

  expect(
    await screen.findByRole("button", { name: /A Patient, 08:00/ })
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: /Tiếp nhận/ })
  ).not.toBeInTheDocument()
})

it("shows a therapist their sessions", async () => {
  open(["patients.roadmaps.view"], {
    [WEEK_SESSIONS]: {
      body: {
        sessions: [
          {
            id: "s",
            patient: { id: "p", full_name: "A Patient", date_of_birth: null },
            therapist: { id: 3, full_name: "Therapist Three" },
            covering_therapist: null,
            status: "recorded",
            is_assessment_only: false,
            starts_at: `${today}T08:00:00+07:00`,
            ends_at: `${today}T08:45:00+07:00`,
          },
        ],
        next_cursor: null,
      },
    },
  })

  await userEvent.click(
    await screen.findByRole("button", {
      name: /A Patient, 08:00, Buổi tập, Hoàn thành/,
    })
  )
  expect(screen.getByRole("dialog")).toHaveTextContent("08:00 – 08:45")
})

it("accepts only the chosen changes of a proposal", async () => {
  const decision = "PUT /api/proposals/proposal/decision"
  const { api } = open(["patients.proposals.decide"], {
    [PROPOSALS]: proposals,
    [decision]: {},
  })

  await userEvent.click(
    await screen.findByRole("button", { name: /Proposed Patient/ })
  )
  expect(screen.getByRole("button", { name: "Từ chối" })).toBeDisabled()
  await userEvent.click(screen.getByRole("checkbox", { name: /right arm/ }))
  await userEvent.click(screen.getByRole("button", { name: "Chấp nhận" }))

  await waitFor(() =>
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
  )
  expect(api.requests).toContainEqual({
    route: decision,
    body: {
      accepted: true,
      accepted_changes: [{ technique_id: "lift", body_region: "right_leg" }],
    },
  })
})

it("keeps the dialog open with the reason when the API refuses", async () => {
  open(["patients.proposals.decide"], {
    [PROPOSALS]: proposals,
    "PUT /api/proposals/proposal/decision": {
      status: 409,
      body: { detail: "This proposal is already decided." },
    },
  })

  await userEvent.click(
    await screen.findByRole("button", { name: /Proposed Patient/ })
  )
  await userEvent.type(screen.getByLabelText("Lý do"), "Not yet")
  await userEvent.click(screen.getByRole("button", { name: "Từ chối" }))

  expect(
    await screen.findByText("This proposal is already decided.")
  ).toBeInTheDocument()
})

it("opens lists that are logged only when a super admin asks", async () => {
  const { api } = open(
    ["patients.proposals.decide"],
    { [PROPOSALS]: proposals },
    "super_admin"
  )

  const show = await screen.findByRole("button", { name: "Hiển thị" })
  expect(api.count(PROPOSALS)).toBe(0)
  await userEvent.click(show)
  expect(await screen.findByText(/Proposed Patient/)).toBeInTheDocument()
  expect(api.count(PROPOSALS)).toBe(1)
})

it("shows waiting orders only to the side that assigns therapists", async () => {
  const { api } = open(
    ["patients.therapy_orders.manage", "patients.roadmaps.view"],
    {
      "GET /api/therapy-orders?status=waiting&limit=100": {
        body: {
          assigned_by: "receptionist",
          orders: [{ ...proposal, kind: "therapy", skill: "physical" }],
          next_cursor: null,
        },
      },
    }
  )

  expect(
    await screen.findByText("Hiện không có việc nào cần bạn xử lý.")
  ).toBeInTheDocument()
  expect(api.count("GET /api/therapy-orders?status=waiting&limit=100")).toBe(1)
})

it("lets a patient answer about a covered visit", async () => {
  const choice = "PUT /api/visits/v/patient-choice"
  const { api } = open([], {
    "GET /api/me/appointments": {
      body: {
        appointments: [
          {
            id: "v",
            kind: "visit",
            patient: { id: "p", full_name: "Test User", date_of_birth: null },
            staff: { id: 2, full_name: "Doctor Two" },
            starts_at: "2100-01-01T02:00:00Z",
            status: "booked",
            may_change: false,
            may_choose: true,
          },
        ],
      },
    },
    [choice]: {},
  })

  await userEvent.click(
    await screen.findByRole("button", { name: "Giữ ngày này" })
  )
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: choice,
      body: { choice: "keep_day" },
    })
  )
  expect(screen.queryByText("Cần bạn xử lý")).not.toBeInTheDocument()
})

it("groups the reception's day by status", async () => {
  open(["appointments.manage"], {
    [VISITS]: {
      body: {
        visits: [
          visit("a", "Booked Patient", "08:00"),
          { ...visit("b", "Here Patient", "09:00"), status: "checked_in" },
        ],
        next_cursor: null,
      },
    },
  })

  const arrived = await screen.findByRole("button", { name: "Đã đến 1" })
  expect(
    screen
      .getAllByRole("heading", { level: 3 })
      .map(({ textContent }) => textContent)
  ).toEqual(["Đã đến 1", "Đã đặt 1"])

  await userEvent.click(arrived)
  expect(
    screen.queryByRole("button", { name: /^Here Patient/ })
  ).not.toBeInTheDocument()
  expect(
    screen.getByRole("button", { name: /^Booked Patient/ })
  ).toBeInTheDocument()
})

it("says when the visits couldn't be loaded, not that there are none", async () => {
  open(["appointments.manage"], { [VISITS]: { status: 500 } })

  expect(
    await screen.findByText(/Không tải được toàn bộ lịch hẹn/)
  ).toBeInTheDocument()
  expect(screen.queryByText("Chưa có lịch hẹn")).not.toBeInTheDocument()
})

it("opens the chat without putting the question in the address", async () => {
  const { api, router } = open(["guidelines.ask"])

  await userEvent.type(
    await screen.findByLabelText("Hỏi hướng dẫn chuyên môn"),
    "A question{Enter}"
  )

  expect(await screen.findByText("The chat")).toBeInTheDocument()
  expect(router.state.location.href).toBe("/chat")
  expect(api.count(VISITS)).toBe(0)
})

it("links only the areas the account may open", async () => {
  open(["guidelines.ask"])

  expect(
    await screen.findByRole("link", { name: "Hướng dẫn chuyên môn" })
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("link", { name: "Quản trị" })
  ).not.toBeInTheDocument()
})

const mine = (change: object) => ({
  "GET /api/me/appointments": { body: { appointments: [] } },
  "GET /api/me/exercises": {
    body: {
      episode_id: "e",
      state: "active",
      exercises: [
        {
          id: "x",
          name: "Sitting up",
          dose: "3 x 10",
          frequency: null,
          stop_signs: null,
          safety_note: null,
          support: null,
          stop_when: null,
          is_today: true,
          times_per_day: 2,
          done_today: 1,
        },
      ],
      ...change,
    },
  },
})

it("lets a patient record an exercise at home", async () => {
  const done = "POST /api/me/exercises/x/results"
  const { api } = open([], { ...mine({}), [done]: { status: 201 } })

  expect(await screen.findByText("1/2")).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Đã tập" }))
  await waitFor(() => expect(api.count(done)).toBe(1))
})

it("shows a patient who feels unwell the emergency number", async () => {
  const report = "POST /api/episodes/e/alerts"
  const { api } = open([], {
    ...mine({ state: "paused", exercises: [] }),
    [report]: { status: 201, body: { alert: { level: "urgent" } } },
    "GET /api/clinic": {
      body: {
        clinic: {
          duty_phone: "0900000001",
          nearby_hospitals: [{ name: "Hospital", phone: "02811112222" }],
        },
      },
    },
  })

  await userEvent.click(
    await screen.findByRole("button", { name: "Thấy không ổn" })
  )
  await userEvent.click(screen.getByRole("checkbox", { name: "Té ngã" }))
  expect(
    screen.queryByRole("link", { name: "Gọi 113 ngay" })
  ).not.toBeInTheDocument()
  await userEvent.click(screen.getByRole("checkbox", { name: "Nói khó" }))
  expect(screen.getByRole("link", { name: "Gọi 113 ngay" })).toHaveAttribute(
    "href",
    "tel:113"
  )
  expect(screen.getByRole("link", { name: "0900000001" })).toBeInTheDocument()
  expect(screen.getByRole("link", { name: "02811112222" })).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Báo phòng khám" }))

  expect(
    await screen.findByText("Phòng khám đã nhận thông tin")
  ).toBeInTheDocument()
  expect(
    api.requests.find(({ route }) => route === report)?.body
  ).toMatchObject({
    symptoms: ["fall", "speech"],
  })
})

it("doesn't stop the exercises for a sign that is only recorded", async () => {
  open([], {
    ...mine({ state: "active", exercises: [] }),
    "POST /api/episodes/e/alerts": {
      status: 201,
      body: { alert: { level: "note" } },
    },
  })
  await userEvent.click(
    await screen.findByRole("button", { name: "Thấy không ổn" })
  )
  await userEvent.click(screen.getByRole("checkbox", { name: /Mệt, mỏi/ }))
  await userEvent.click(screen.getByRole("button", { name: "Báo phòng khám" }))
  expect(await screen.findByText(/đã được ghi vào hồ sơ/)).toBeInTheDocument()
  expect(screen.queryByText(/Tạm ngừng tập/)).not.toBeInTheDocument()
})

it("puts who feels unwell first, and only their doctor closes it", async () => {
  const alert = {
    id: "u",
    episode_id: "e",
    patient: { id: "q", full_name: "Unwell Patient", date_of_birth: null },
    phone: null,
    level: "urgent",
    symptoms: ["speech"],
    note: null,
    reported_by: { id: 9, full_name: "Some Relative" },
    reported_at: "2026-02-01T00:00:00Z",
    may_close: false,
  }
  open(["patients.roadmaps.view", "patients.proposals.decide"], {
    [PROPOSALS]: proposals,
    "GET /api/alerts": { body: { alerts: [alert] } },
  })

  const row = await screen.findByRole("button", { name: /Unwell Patient/ })
  await screen.findByRole("button", { name: /Proposed Patient/ })
  expect(row.closest("ul")?.querySelector("button")).toBe(row)
  await userEvent.click(row)
  expect(screen.getByRole("dialog")).toHaveTextContent("Nói khó")
  expect(
    screen.queryByRole("button", { name: "Cho phép tập lại" })
  ).not.toBeInTheDocument()
})

it("records who didn't come", async () => {
  const absence = "PUT /api/visits/a/absence"
  const { api } = open(["appointments.manage"], {
    [VISITS]: {
      body: { visits: [visit("a", "A Patient", "00:00")], next_cursor: null },
    },
    [absence]: {},
  })
  await userEvent.click(
    await screen.findByRole("button", { name: /^A Patient, 00:00/ })
  )
  await userEvent.click(screen.getByRole("button", { name: "Vắng" }))
  await waitFor(() => expect(api.count(absence)).toBe(1))
})

it("needs a note to approve ending a treatment", async () => {
  const decision = "PUT /api/episodes/e/closure/decision"
  const { api } = open(["patients.closures.decide"], {
    "GET /api/episode-closures": {
      body: {
        closures: [
          {
            id: "c",
            episode_id: "e",
            patient: {
              id: "p",
              full_name: "Lost Patient",
              date_of_birth: null,
            },
            reason: "lost_contact",
            status: "pending",
            summary: "Phoned three times",
            due_on: "2026-01-02",
            is_due: true,
            requested_by: { id: 1, full_name: "Doctor One" },
            requested_at: "2026-01-01T00:00:00Z",
          },
        ],
      },
    },
    [decision]: {},
  })
  await userEvent.click(
    await screen.findByRole("button", { name: /Lost Patient/ })
  )
  const approve = screen.getByRole("button", { name: "Đóng đợt điều trị" })
  expect(approve).toBeDisabled()
  await userEvent.type(screen.getByLabelText("Ghi chú"), "Agreed")
  await userEvent.click(approve)
  await waitFor(() => expect(api.count(decision)).toBe(1))
  expect(api.requests.find(({ route }) => route === decision)?.body).toEqual({
    is_approved: true,
    note: "Agreed",
  })
})

it("offers somebody at work for an assessment, also without a free slot", async () => {
  const order = { ...proposal, kind: "assessment", skill: "physical" }
  open(["appointments.staff.assign"], {
    "GET /api/therapy-orders?status=waiting&limit=100": {
      body: {
        assigned_by: "receptionist",
        orders: [{ ...order, session_count: null, preferred_therapist: null }],
        next_cursor: null,
      },
    },
    "GET /api/therapy-orders/proposal/therapist-candidates": {
      body: {
        candidates: [
          {
            therapist: { id: 3, full_name: "Therapist Three" },
            is_working_now: true,
            next_slots: [],
          },
        ],
      },
    },
  })
  await userEvent.click(await screen.findByText(/Proposed Patient/))
  expect(
    await screen.findByRole("radio", { name: /Therapist Three/ })
  ).toBeInTheDocument()
  expect(screen.getByText("Đang trong ca")).toBeInTheDocument()
  expect(screen.queryByText(/^Trống/)).toBeNull()
})

it("sends a therapist from their own assessment order to its page", async () => {
  const assigned = (id: string, patient: string, change: object = {}) => ({
    id,
    patient: { id: `patient-${id}`, full_name: patient, date_of_birth: null },
    kind: "assessment",
    skill: "physical",
    session_count: null,
    preferred_therapist: null,
    therapist: { id: account.id, full_name: account.full_name },
    created_at: "2026-01-01T00:00:00Z",
    ...change,
  })
  open(["patients.roadmaps.view", "patients.therapy_sessions.record"], {
    "GET /api/therapy-orders?status=assigned&limit=100": {
      body: {
        assigned_by: "receptionist",
        orders: [
          assigned("mine", "My Patient"),
          assigned("training", "Trained Patient", { kind: "therapy" }),
          assigned("theirs", "Their Patient", {
            therapist: { id: 3, full_name: "Therapist Three" },
          }),
        ],
        next_cursor: null,
      },
    },
  })
  expect(
    await screen.findByRole("link", { name: /Lượng giá cần làm.*My Patient/ })
  ).toHaveAttribute("href", "/assessments/mine")
  expect(screen.queryByText(/Trained Patient|Their Patient/)).toBeNull()
})
