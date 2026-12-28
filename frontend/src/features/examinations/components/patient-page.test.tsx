import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { PatientPage } from "./patient-page"

const me = { id: 7, full_name: "Test User" }
const other = { id: 8, full_name: "Main Doctor" }
const CLOSE = "PUT /api/episodes/e/closure"
const SAVE = "POST /api/episodes/e/examinations"

const last = {
  id: "x",
  version_no: 1,
  diagnosis: "Ischemic stroke",
  is_stroke: true,
  stroke_type: "ischemic",
  affected_side: "left",
  onset_at: "2026-01-02T01:00:00Z",
  onset_estimated: false,
  is_new_stroke_suspected: false,
  is_emergency: false,
  nihss: 4,
  mrs: null,
  barthel: 55,
  time_stage: "early_recovery",
  clinical_stage: "spastic",
  clinical_stage_status: "confirmed",
  stage_reason: null,
  findings: [{ factor_code: "can_sit", answer: "yes", body_region: null }],
  outpatient_fitness: null,
  recorded_by: other,
  recorded_at: "2026-02-01T01:00:00Z",
}

const closure = {
  id: "c",
  episode_id: "e",
  reason: "lost_contact",
  status: "pending",
  summary: "Stopped coming",
  is_commitment_signed: false,
  due_on: "2026-03-01",
  is_due: false,
  requested_by: me,
  requested_at: "2026-02-01T01:00:00Z",
}

function open(
  mainDoctor: typeof me,
  permissions: Array<string>,
  state: { is_closing?: boolean; hospitalized_at?: string } = {}
) {
  const today = clinicToday()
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
        permissions: permissions.map((node) => ({
          node,
          allowed: true,
          source: { type: "role" },
        })),
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    "GET /api/patients/p": {
      body: {
        patient: {
          id: "p",
          full_name: "Some Patient",
          date_of_birth: "1960-01-31",
          episodes: [
            {
              id: "e",
              status: "admitted",
              admitted_at: "2026-01-01",
              closed_at: null,
              hospitalized_at: null,
              is_closing: false,
              ...state,
              doctor: mainDoctor,
            },
          ],
        },
      },
    },
    "GET /api/episodes/e/examinations": { body: { examinations: [last] } },
    [`GET /api/visits?from=${today}&to=${today}&patient_id=p&status=checked_in`]:
      {
        body: {
          visits: [
            {
              id: "v",
              doctor: mainDoctor,
              covering_doctor: mainDoctor.id === me.id ? null : me,
            },
          ],
        },
      },
    "GET /api/episodes/e/roadmap-versions": { body: { roadmaps: [] } },
    "GET /api/episodes/e/closure": {
      body: { closure: { ...closure, status: "approved", is_due: false } },
    },
    [CLOSE]: { body: { closure } },
    [SAVE]: { status: 201, body: { examination: last } },
  })
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/patients/$patientId",
        component: () => <PatientPage patientId="p" examines={false} />,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/home",
        component: () => <p>Home</p>,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/patients/p"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

const doctorMay = ["patients.roadmaps.view", "patients.visits.manage"]

async function pick(question: string | RegExp, answer: string) {
  const group = await screen.findByRole("radiogroup", { name: question })
  await userEvent.click(within(group).getByRole("radio", { name: answer }))
}

it("records what the main doctor found, and never guesses the rest", async () => {
  const api = open(me, doctorMay)
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "New examination" })
  )
  // Filled in from the last time, unlike what has to be looked at again.
  expect(screen.getByLabelText("Diagnosis")).toHaveValue("Ischemic stroke")
  expect(
    within(screen.getByRole("radiogroup", { name: /^Stage/ })).getByRole(
      "radio",
      { name: "Spastic" }
    )
  ).not.toBeChecked()

  await pick("Do you suspect a new stroke?", "No")
  await pick(/^Stage/, "Integration")
  await pick("Can stand", "Yes")
  await pick("Fracture that hasn't healed", "No")
  await user.type(screen.getByLabelText(/^Barthel/), "60")
  await pick("Is it safe for them?", "Yes")
  await user.type(screen.getByLabelText("Reason"), "Stable")
  await user.type(screen.getByLabelText("Why there is no paper"), "Lost")
  await user.click(
    screen.getByRole("button", { name: "Save and finish the visit" })
  )

  expect(
    await screen.findByRole("button", { name: "New examination" })
  ).toBeInTheDocument()
  const sent = api.requests.find(({ route }) => route === SAVE)?.body
  expect(sent).toMatchObject({
    visit_id: "v",
    onset_at: "2026-01-02T01:00:00.000Z",
    clinical_stage: "integration",
    is_new_stroke_suspected: false,
    barthel: 60,
    findings: [
      { factor_code: "can_stand", answer: "yes" },
      { factor_code: "unhealed_fracture", answer: "no" },
    ],
    outpatient_fitness: { is_fit: true, no_discharge_paper_reason: "Lost" },
  })
})

it("warns about an emergency, and lets a covering doctor go once the visit is over", async () => {
  const api = open(other, doctorMay)
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "New examination" })
  )
  expect(screen.queryByText("Outpatient treatment")).toBeNull()
  await pick("Do you suspect a new stroke?", "Yes")
  expect(screen.getByRole("alert")).toHaveTextContent("emergency")
  await pick(/^Stage/, "Spastic")
  await user.click(
    screen.getByRole("button", { name: "Save and finish the visit" })
  )
  expect(await screen.findByText("Home")).toBeInTheDocument()
  // The record is closed to them now, so nothing asks for it again.
  const reads = api.requests.filter(
    ({ route }) => route === "GET /api/episodes/e/examinations"
  )
  expect(reads).toHaveLength(1)
})

it("shows a therapist the examination, without a way to change it", async () => {
  open(other, ["patients.roadmaps.view"])
  expect(await screen.findByText("Ischemic stroke")).toBeInTheDocument()
  expect(screen.getAllByText("Unknown")).toHaveLength(7)
  expect(screen.queryByRole("button", { name: "New examination" })).toBeNull()
})

it("asks to end the treatment of somebody who can't be reached", async () => {
  const api = open(me, [...doctorMay, "patients.roadmaps.approve"])
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "End the treatment" })
  )
  await user.selectOptions(screen.getByLabelText("Reason"), "lost_contact")
  await user.type(screen.getByLabelText("Summary"), "Stopped coming")
  await user.click(screen.getByRole("button", { name: "Ask to end it" }))
  // It only waits, so the doctor stays on the record.
  expect(
    await screen.findByRole("button", { name: "End the treatment" })
  ).toBeInTheDocument()
  expect(api.requests.find(({ route }) => route === CLOSE)?.body).toEqual({
    reason: "lost_contact",
    summary: "Stopped coming",
    is_commitment_signed: false,
  })
})

it("shows what holds the treatment up", async () => {
  open(me, [...doctorMay, "patients.roadmaps.approve"], {
    is_closing: true,
    hospitalized_at: "2026-02-01T01:00:00Z",
  })
  expect(await screen.findByText(/In hospital since/)).toBeInTheDocument()
  expect(
    await screen.findByText(/The main doctor can end it from 1 Mar 2026/)
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: "They are in hospital" })
  ).toBeNull()
})
