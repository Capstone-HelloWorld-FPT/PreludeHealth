import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor, within } from "@testing-library/react"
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
const ORDER = "POST /api/episodes/e/therapy-orders"
const ORDERS = "GET /api/therapy-orders?episode_id=e&limit=100"

const noRoadmap = {
  "GET /api/episodes/e/roadmap": {
    body: { roadmap: null, is_treatment_agreed: false },
  },
  "GET /api/episodes/e/exercise-results": { body: { results: [] } },
}

const assessment = {
  id: "o",
  kind: "assessment",
  skill: "physical",
  session_count: null,
  status: "assigned",
  therapist: { id: 9, full_name: "Therapist Nine" },
}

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
  state: { is_closing?: boolean; hospitalized_at?: string } = {},
  replies: Parameters<typeof stubApi>[0] = {}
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
    "GET /api/episodes/e/scores": { body: { scores: [] } },
    [ORDERS]: { body: { orders: [] } },
    ...replies,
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
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  // Filled in from the last time, unlike what has to be looked at again.
  expect(screen.getByLabelText("Chẩn đoán")).toHaveValue("Ischemic stroke")
  expect(
    within(screen.getByRole("radiogroup", { name: /^Giai đoạn/ })).getByRole(
      "radio",
      { name: "Liệt cứng" }
    )
  ).not.toBeChecked()

  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn/, "Hòa nhập")
  await pick("Đứng được", "Có")
  await pick("Gãy xương chưa lành", "Không")
  await user.type(screen.getByLabelText(/^Barthel/), "60")
  await pick("Có an toàn để điều trị ngoại trú?", "Có")
  await user.type(screen.getByLabelText("Lý do"), "Stable")
  await user.type(screen.getByLabelText("Lý do không có giấy ra viện"), "Lost")
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  )

  expect(
    await screen.findByRole("button", { name: "Khám mới" })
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
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  expect(screen.queryByText("Điều trị ngoại trú")).toBeNull()
  await pick("Có nghi đột quỵ mới không?", "Có")
  expect(screen.getByRole("alert")).toHaveTextContent("cấp cứu")
  await pick(/^Giai đoạn/, "Liệt cứng")
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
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
  expect(screen.getAllByText("Chưa rõ")).toHaveLength(7)
  expect(screen.queryByRole("button", { name: "Khám mới" })).toBeNull()
})

it("asks to end the treatment of somebody who can't be reached", async () => {
  const api = open(me, [...doctorMay, "patients.roadmaps.approve"])
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "Đóng đợt điều trị" })
  )
  await user.selectOptions(screen.getByLabelText("Lý do"), "lost_contact")
  await user.type(screen.getByLabelText("Tổng kết"), "Stopped coming")
  await user.click(screen.getByRole("button", { name: "Đề nghị đóng" }))
  // It only waits, so the doctor stays on the record.
  expect(
    await screen.findByRole("button", { name: "Đóng đợt điều trị" })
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
  expect(await screen.findByText(/Đang nằm viện từ/)).toBeInTheDocument()
  expect(
    await screen.findByText(/Bác sĩ chính có thể đóng từ 01\/03\/2026/)
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: "Người bệnh đang nằm viện" })
  ).toBeNull()
})

it("saves the diagnosis and orders an assessment while the visit stays open", async () => {
  const api = open(
    me,
    [...doctorMay, "patients.therapy_orders.manage"],
    {},
    { ...noRoadmap, [ORDER]: { status: 201, body: { order: assessment } } }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn/, "Liệt cứng")
  const assess = screen.getByRole("button", {
    name: "Lưu và chỉ định lượng giá",
  })
  await user.click(assess)

  const dialog = await screen.findByRole("dialog", {
    name: "Chỉ định lượng giá",
  })
  expect(within(dialog).queryByLabelText("Số buổi tập")).toBeNull()
  await user.click(within(dialog).getByRole("button", { name: "Chỉ định" }))

  await waitFor(() => expect(api.count(ORDER)).toBe(1))
  const sent = (route: string) =>
    api.requests.find((request) => request.route === route)?.body
  expect(sent(SAVE)).not.toHaveProperty("visit_id")
  expect(sent(ORDER)).toMatchObject({ kind: "assessment", skill: "physical" })
  expect(sent(ORDER)).not.toHaveProperty("session_count")
})

it("completes the visit when the Enter key saves the examination", async () => {
  const api = open(me, [...doctorMay, "patients.therapy_orders.manage"])
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await user.click(
    screen.getByRole("button", { name: "Lưu và chỉ định lượng giá" })
  )
  // Something required is still missing.
  expect(api.count(SAVE)).toBe(0)

  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn/, "Liệt cứng")
  await user.type(screen.getByLabelText("Chẩn đoán"), "{Enter}")
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    visit_id: "v",
  })
})

it("shows the scores, and lets the main doctor score or cancel an open order", async () => {
  open(
    me,
    [...doctorMay, "patients.therapy_orders.manage"],
    {},
    {
      ...noRoadmap,
      [ORDERS]: {
        body: {
          orders: [
            assessment,
            { ...assessment, id: "old", status: "completed" },
          ],
        },
      },
      "GET /api/episodes/e/scores": {
        body: {
          scores: [
            {
              id: "score",
              barthel: 65,
              fim: 90,
              order_id: "old",
              recorded_by: { id: 9, full_name: "Therapist Nine" },
              recorded_at: "2026-02-01T20:00:00Z",
            },
          ],
        },
      },
    }
  )
  expect(await screen.findByText("Barthel 65 · FIM 90")).toBeInTheDocument()
  expect(
    screen.getByText("Người thực hiện: Therapist Nine")
  ).toBeInTheDocument()
  // Late in the evening elsewhere is already the next day at the clinic.
  expect(screen.getByText("02/02/2026")).toBeInTheDocument()
  expect(screen.getByRole("button", { name: "Tự chấm" })).toHaveAttribute(
    "href",
    "/assessments/o"
  )
  expect(screen.getAllByRole("button", { name: "Hủy chỉ định" })).toHaveLength(
    1
  )
})

it("tells a therapist to wait for the order before they score", async () => {
  open(
    other,
    ["patients.roadmaps.view", "patients.therapy_sessions.record"],
    {},
    noRoadmap
  )
  expect(
    await screen.findByText("Chờ bác sĩ chẩn đoán và chỉ định.")
  ).toBeInTheDocument()
})
