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

import { AssessmentPage } from "./assessment-page"

const LOAD = "GET /api/therapy-orders/o/assessment"
const SAVE = "POST /api/therapy-orders/o/assessment"
const me = { id: 7, full_name: "Test User" }

const assessment = {
  order: {
    id: "o",
    episode_id: "e",
    patient: {
      id: "p",
      full_name: "Some Patient",
      date_of_birth: "1960-01-31",
    },
    kind: "assessment",
    skill: "physical",
    status: "assigned",
    therapist: me as typeof me | null,
  },
  diagnosis: {
    diagnosis: "Ischemic stroke",
    is_stroke: true,
    stroke_type: "ischemic",
    affected_side: "left",
    recorded_by: { id: 8, full_name: "Main Doctor" },
    recorded_at: "2026-02-01T01:00:00Z",
  },
  score: null,
  may_score: true,
}

function open(
  change: object = {},
  answer: Parameters<typeof stubApi>[0][string] = { status: 201 }
) {
  const load = { body: { assessment: { ...assessment, ...change } } }
  const api = stubApi({
    "GET /api/auth/me": {
      body: {
        account: {
          ...me,
          first_name: "Test",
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
    [LOAD]: load,
    [SAVE]: answer,
  })
  const root = createRootRoute()
  const page = (path: string, component: () => React.ReactNode) =>
    createRoute({ getParentRoute: () => root, path, component })
  const router = createRouter({
    routeTree: root.addChildren([
      page("/assessments/$orderId", () => <AssessmentPage orderId="o" />),
      page("/home", () => <p>Home</p>),
      page("/patients/$patientId", () => <p>Record</p>),
    ]),
    history: createMemoryHistory({ initialEntries: ["/assessments/o"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return { ...api, load }
}

async function score(barthel: string) {
  await userEvent.type(await screen.findByLabelText(/^Barthel/), barthel)
  await userEvent.click(screen.getByRole("button", { name: "Lưu điểm" }))
}

it("saves the Barthel without a FIM, and leaves before the order is closed to the therapist", async () => {
  const api = open()
  expect(await screen.findByText("Ischemic stroke")).toBeInTheDocument()
  await score("65")

  expect(await screen.findByText("Home")).toBeInTheDocument()
  const sent = api.requests.find(({ route }) => route === SAVE)?.body
  expect(sent).toEqual({ client_key: expect.any(String), barthel: 65 })
  expect(api.count(LOAD)).toBe(1)
})

it("marks the Barthel that is missing and sends nothing", async () => {
  const api = open()
  await userEvent.click(await screen.findByRole("button", { name: "Lưu điểm" }))
  expect(screen.getByLabelText(/^Barthel/)).toHaveAttribute(
    "aria-invalid",
    "true"
  )
  expect(api.count(SAVE)).toBe(0)
})

it("takes a doctor who scored back to the patient", async () => {
  open({ order: { ...assessment.order, status: "waiting", therapist: null } })
  await score("65")
  expect(await screen.findByText("Record")).toBeInTheDocument()
})

it("keeps what was typed when the API refuses", async () => {
  open(
    {},
    {
      status: 409,
      body: { title: "Conflict", detail: "The treatment is interrupted." },
    }
  )
  await userEvent.type(await screen.findByLabelText(/^FIM/), "80")
  await score("65")
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The treatment is interrupted."
  )
  expect(screen.getByLabelText(/^Barthel/)).toHaveValue(65)
  expect(screen.getByLabelText(/^FIM/)).toHaveValue(80)
})

it("waits for the doctor's diagnosis", async () => {
  open({ diagnosis: null, may_score: false })
  expect(
    await screen.findByText("Chờ bác sĩ chẩn đoán và chỉ định.")
  ).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Lưu điểm" })).toBeNull()
})

it("only shows a score that was saved", async () => {
  open({
    may_score: false,
    score: {
      id: "s",
      barthel: 65,
      fim: null,
      order_id: "o",
      recorded_by: { id: 9, full_name: "Therapist Nine" },
      recorded_at: "2026-02-01T02:00:00Z",
    },
  })
  expect(await screen.findByText("65")).toBeInTheDocument()
  expect(screen.getByText(/Therapist Nine/)).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Lưu điểm" })).toBeNull()
})

it("keeps saying the score was not saved after the order ended elsewhere", async () => {
  const api = open(
    {},
    { status: 409, body: { detail: "Chỉ định này đã kết thúc." } }
  )
  await screen.findByText("Ischemic stroke")
  api.load.body.assessment = {
    ...assessment,
    status: "completed",
    may_score: false,
  } as typeof assessment
  await score("50")

  await waitFor(() =>
    expect(screen.queryByLabelText(/^Barthel/)).not.toBeInTheDocument()
  )
  expect(screen.getByText(/chưa được lưu/)).toHaveTextContent(
    "Chỉ định này đã kết thúc."
  )
  await userEvent.click(screen.getByRole("button", { name: "Đóng" }))
  expect(screen.queryByText(/chưa được lưu/)).not.toBeInTheDocument()
})
