import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { SessionPage } from "./session-page"

const SAVE = "PUT /api/therapy-sessions/s/record"

const item = (id: string, name: string) => ({
  id,
  technique_id: `t-${id}`,
  name,
  skill: "physical",
  group: "suitable",
  dose: "3 x 10",
  frequency: null,
  stop_signs: null,
  safety_note: null,
  is_home: false,
  home_days: [],
  home_times_per_day: null,
  home_support: null,
  home_stop_when: null,
  is_locked: false,
  citations: [],
})

const session = {
  id: "s",
  episode_id: "e",
  order_id: "o",
  patient: { id: "p", full_name: "Some Patient", date_of_birth: null },
  starts_at: "2026-01-01T01:00:00Z",
  status: "checked_in",
  is_assessment_only: false,
  blocked: null,
  exercises: [item("a", "Sitting"), item("b", "Standing")],
  systolic: null,
  diastolic: null,
  pulse: null,
  note: null,
  results: [],
  may_record: true,
}

function open(change: object = {}) {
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
        permissions: [
          "patients.roadmaps.view",
          "patients.therapy_sessions.record",
        ].map((node) => ({ node, allowed: true, source: { type: "role" } })),
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    "GET /api/therapy-sessions/s/work": {
      body: { session: { ...session, ...change } },
    },
    [SAVE]: { body: { session } },
  })
  const router = createRouter({
    routeTree: createRootRoute({
      component: () => <SessionPage sessionId="s" />,
    }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

it("records the vital signs and every exercise, with a reason for what was cut short", async () => {
  const api = open()

  await userEvent.type(await screen.findByLabelText("Tâm thu, mmHg"), "125")
  await userEvent.type(screen.getByLabelText("Tâm trương, mmHg"), "80")
  await userEvent.type(screen.getByLabelText("Mạch (lần/phút)"), "75")
  await userEvent.click(screen.getAllByRole("radio", { name: "Đã tập" })[0])
  await userEvent.click(
    screen.getAllByRole("radio", { name: "Tập một phần" })[1]
  )
  await userEvent.type(
    screen.getByLabelText("Lý do Standing chưa tập đủ"),
    "Tired"
  )
  await userEvent.click(screen.getByRole("button", { name: "Lưu và hoàn tất" }))

  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toEqual({
    systolic: 125,
    diastolic: 80,
    pulse: 75,
    results: [
      { item_id: "a", result: "done" },
      { item_id: "b", result: "partial", reason: "Tired" },
    ],
  })
})

it("says why nobody may exercise", async () => {
  open({ blocked: "The roadmap is paused.", may_record: false })

  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The roadmap is paused."
  )
  expect(
    screen.queryByRole("button", { name: "Lưu và hoàn tất" })
  ).not.toBeInTheDocument()
})

it("leads from an assessment session to its scores, not to the record", async () => {
  open({ is_assessment_only: true, exercises: [] })
  expect(
    await screen.findByRole("button", { name: "Chấm điểm" })
  ).toHaveAttribute("href", "/assessments/o")
  expect(screen.queryByRole("link", { name: "Some Patient" })).toBeNull()
})
