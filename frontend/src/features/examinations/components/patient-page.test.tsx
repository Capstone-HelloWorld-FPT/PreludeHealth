import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { addDays, clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ExaminationPage } from "./examination-page"
import { PatientPage } from "./patient-page"

const me = { id: 7, full_name: "Test User" }
const other = { id: 8, full_name: "Main Doctor" }
const CLOSE = "PUT /api/episodes/e/closure"
const SAVE = "POST /api/episodes/e/examinations"
const ORDER = "POST /api/episodes/e/therapy-orders"
const GOALS = "POST /api/episodes/e/treatment-goals"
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
  created_at: "2026-01-02T01:00:00Z",
  doctor: me,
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
  onset_hour_unknown: false,
  is_new_stroke_suspected: false,
  is_emergency: false,
  nihss: 4,
  mrs: null,
  barthel: 55,
  fim: null,
  time_stage: "early_recovery",
  time_stage_source: "auto",
  time_stage_reason: null,
  is_time_stage_uncertain: false,
  time_stage_proposal: null,
  clinical_stage: "spastic",
  clinical_stage_status: "confirmed",
  stage_reason: null,
  findings: [
    { factor_code: "can_sit", answer: "yes", body_region: null, grade: null },
    {
      factor_code: "muscle_strength",
      answer: "graded",
      body_region: "left_arm",
      grade: 2,
    },
    {
      factor_code: "unhealed_fracture",
      answer: "yes",
      body_region: "trunk",
      grade: null,
    },
  ],
  outpatient_fitness: null,
  recorded_by: other,
  recorded_at: "2026-02-01T01:00:00Z",
}

const goals = {
  id: "g",
  version_no: 1,
  status: "confirmed",
  patient_wish: "Walk to the market",
  goals: [
    {
      id: "goal",
      activity: "Walk 50 metres",
      measure: "Without help",
      review_on: "2099-03-01",
    },
  ],
  recorded_by: me,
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
  replies: Parameters<typeof stubApi>[0] = {},
  at = "/patients/p"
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
    "GET /api/episodes/e/examinations": {
      body: { examinations: [last], fitness_in_force: null },
    },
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
    "GET /api/episodes/e/treatment-goals": { body: { treatment_goals: [] } },
    [GOALS]: { status: 201, body: { treatment_goals: goals } },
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
        path: "/patients/$patientId/examinations/$examinationId",
        component: () => <ExaminationPage patientId="p" examinationId="x" />,
      }),
      createRoute({
        getParentRoute: () => root,
        path: "/home",
        component: () => <p>Home</p>,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: [at] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

const stageReason = "Lý do chọn giai đoạn"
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
    within(
      screen.getByRole("radiogroup", { name: /^Giai đoạn lâm sàng/ })
    ).getByRole("radio", { name: "Liệt cứng" })
  ).not.toBeChecked()

  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn lâm sàng/, "Hòa nhập")
  await user.type(screen.getByLabelText(stageReason), "Moves freely")
  await pick("Đứng được", "Có")
  await pick(/^Gãy xương chưa liền/, "Có")
  const fractures = screen.getByRole("group", { name: /^Gãy xương chưa liền/ })
  await user.click(
    within(fractures).getByRole("checkbox", { name: "Cột sống" })
  )
  await user.click(
    within(fractures).getByRole("checkbox", { name: "Tay phải" })
  )
  const strength = screen.getByRole("group", { name: "Cơ lực" })
  await user.selectOptions(within(strength).getByLabelText("Tay trái"), "2")
  await user.selectOptions(within(strength).getByLabelText("Tay phải"), "5")
  await user.type(screen.getByLabelText(/^Barthel/), "60")
  await user.type(screen.getByLabelText(/^FIM/), "90")
  await pick("Có an toàn để điều trị ngoại trú?", "Có")
  await user.type(screen.getByLabelText("Lý do"), "Stable")
  await user.type(screen.getByLabelText("Lý do không có giấy ra viện"), "Lost")
  const save = screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  await user.type(screen.getByLabelText(/^Bệnh kèm theo/), "Hypertension")
  await user.click(save)
  expect(api.requests.some(({ route }) => route === SAVE)).toBe(false)
  await user.click(screen.getByRole("checkbox", { name: "Không dùng thuốc" }))
  await user.click(save)

  expect(
    await screen.findByRole("button", { name: "Khám mới" })
  ).toBeInTheDocument()
  const sent = api.requests.find(({ route }) => route === SAVE)?.body
  expect(sent).toMatchObject({
    visit_id: "v",
    onset_at: "2026-01-02T01:00:00.000Z",
    clinical_stage: "integration",
    stage_reason: "Moves freely",
    is_new_stroke_suspected: false,
    barthel: 60,
    fim: 90,
    findings: [
      { factor_code: "can_stand", answer: "yes" },
      {
        factor_code: "muscle_strength",
        answer: "graded",
        body_region: "left_arm",
        grade: 2,
      },
      {
        factor_code: "muscle_strength",
        answer: "graded",
        body_region: "right_arm",
        grade: 5,
      },
      {
        factor_code: "unhealed_fracture",
        answer: "yes",
        body_region: "right_arm",
      },
      { factor_code: "unhealed_fracture", answer: "yes", body_region: "spine" },
    ],
    outpatient_fitness: {
      is_fit: true,
      comorbidities: ["Hypertension"],
      current_medicines: [],
      no_discharge_paper_reason: "Lost",
    },
  })
})

const fitness = {
  is_fit: true,
  reason: "Stable",
  comorbidities: ["Hypertension"],
  current_medicines: ["Aspirin"],
  discharge_paper_file_id: "f",
  discharge_paper_issuer: "City Hospital",
  discharge_paper_date: "2026-01-20",
  no_discharge_paper_reason: null,
  decided_by: me,
  decided_at: "2026-02-01T01:00:00Z",
}
const decided = {
  "GET /api/episodes/e/examinations": {
    body: {
      examinations: [
        { ...last, id: "z", version_no: 2 },
        { ...last, outpatient_fitness: fitness },
      ],
      fitness_in_force: fitness,
    },
  },
}

it("shows the decision about outpatient treatment that still counts", async () => {
  open(other, ["patients.roadmaps.view"], {}, decided)
  expect(
    await screen.findByText(/^Đủ điều kiện điều trị ngoại trú: Stable/)
  ).toHaveTextContent("Test User")
  const rows = screen.getAllByRole("button", { name: /^Xem chi tiết lần khám/ })
  expect(rows).toHaveLength(2)
  expect(rows[1]).toHaveAttribute("href", "/patients/p/examinations/x")
  expect(screen.queryByRole("button", { name: "Xem giấy ra viện" })).toBeNull()
})

it("uploads the photo of a new discharge paper before it saves", async () => {
  const UPLOAD = "POST /api/discharge-paper-files"
  const api = open(
    me,
    doctorMay,
    {},
    {
      ...decided,
      [UPLOAD]: { status: 201, body: { file_id: "new" } },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
  await pick("Có an toàn để điều trị ngoại trú?", "Có")
  await user.type(screen.getByLabelText("Lý do"), "Stable")
  expect(screen.getByText(/^Đang dùng ảnh đã lưu/)).toBeInTheDocument()
  await user.upload(
    screen.getByLabelText("Ảnh hoặc bản quét giấy ra viện"),
    new File(["paper"], "paper.png", { type: "image/png" })
  )
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  )
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.count(UPLOAD)).toBe(1)
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    outpatient_fitness: {
      discharge_paper_file_id: "new",
      discharge_paper_issuer: "City Hospital",
      comorbidities: ["Hypertension"],
      current_medicines: ["Aspirin"],
    },
  })
})

it("keeps the form when the photo can't be uploaded", async () => {
  const api = open(
    me,
    doctorMay,
    {},
    {
      ...decided,
      "POST /api/discharge-paper-files": {
        status: 413,
        body: { title: "Too large", status: 413, detail: "Tệp lớn hơn 10 MB." },
      },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
  await pick("Có an toàn để điều trị ngoại trú?", "Có")
  await user.type(screen.getByLabelText("Lý do"), "Stable")
  await user.upload(
    screen.getByLabelText("Ảnh hoặc bản quét giấy ra viện"),
    new File(["paper"], "paper.png", { type: "image/png" })
  )
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  )
  expect(await screen.findByText("Tệp lớn hơn 10 MB.")).toBeInTheDocument()
  expect(screen.getByLabelText("Lý do")).toHaveValue("Stable")
  expect(api.count(SAVE)).toBe(0)
})

const emergency = {
  [SAVE]: {
    status: 201,
    body: { examination: { ...last, id: "y", is_emergency: true } },
  },
  "PUT /api/examinations/y/hospital-transfer": { status: 204 },
}

async function saveNewStroke(user: ReturnType<typeof userEvent.setup>) {
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
  expect(screen.getByRole("link", { name: "Gọi 113 ngay" })).toHaveAttribute(
    "href",
    "tel:113"
  )
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  )
}

it("keeps showing an emergency to a covering doctor whose visit is over", async () => {
  const api = open(other, doctorMay, {}, emergency)
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Có nghi đột quỵ mới không?", "Có")
  await saveNewStroke(user)

  const transferred = await screen.findByRole("button", {
    name: "Xác nhận đã chuyển viện",
  })
  expect(screen.getByRole("alert")).toHaveTextContent("Đã báo bác sĩ chính")
  await user.click(transferred)
  expect(await screen.findByRole("status")).toHaveTextContent("nằm viện")
  await user.click(screen.getByRole("button", { name: "Xong" }))
  expect(await screen.findByText("Home")).toBeInTheDocument()
  // The record is closed to them now, so nothing asks for it again.
  const reads = api.requests.filter(
    ({ route }) => route === "GET /api/episodes/e/examinations"
  )
  expect(reads).toHaveLength(1)
})

it("doesn't let outpatient treatment hold up an emergency", async () => {
  const api = open(me, doctorMay, {}, emergency)
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Có an toàn để điều trị ngoại trú?", "Có")
  await pick("Có nghi đột quỵ mới không?", "Có")
  expect(screen.queryByText("Điều trị ngoại trú")).toBeNull()
  await saveNewStroke(user)

  await user.click(await screen.findByRole("button", { name: "Xong" }))
  expect(
    await screen.findByRole("button", { name: "Khám mới" })
  ).toBeInTheDocument()
  const sent = api.requests.find(({ route }) => route === SAVE)?.body
  expect(sent).toMatchObject({ is_new_stroke_suspected: true })
  expect(sent).not.toHaveProperty("outpatient_fitness")
})

it("shows a therapist the examination, without a way to change it", async () => {
  open(other, ["patients.roadmaps.view"])
  expect(await screen.findByText("Ischemic stroke")).toBeInTheDocument()
  expect(screen.getByText("Hồi phục sớm · Barthel 55")).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: /mục tiêu/ })).toBeNull()
  expect(screen.queryByRole("button", { name: "Khám mới" })).toBeNull()
})

it("shows one examination in full, with what is still unanswered", async () => {
  open(me, doctorMay, {}, decided, "/patients/p/examinations/x")
  const movement = await screen.findByRole("list", { name: "Vận động" })
  const answerTo = (question: string) =>
    within(movement).getByText(question).closest("li")
  expect(answerTo("Tự ngồi được")).toHaveTextContent("Có")
  expect(answerTo("Đứng được")).toHaveTextContent("Chưa trả lời")
  expect(answerTo("Cơ lực")).toHaveTextContent("Tay trái: bậc 2")
  expect(screen.getByText(/^Đã trả lời 3 trên \d+ câu\.$/)).toBeInTheDocument()
  expect(screen.getByText(/bị tính là thiếu dữ liệu/)).toBeInTheDocument()
  expect(screen.getAllByText("Chưa chấm")).toHaveLength(2)
  expect(
    screen.getByRole("button", { name: "Xem giấy ra viện" })
  ).toBeInTheDocument()
  expect(
    screen.getByRole("button", { name: "Quay lại hồ sơ" })
  ).toHaveAttribute("href", "/patients/p")
})

it("doesn't show an examination to who may not open the record", async () => {
  const api = open(other, [], {}, {}, "/patients/p/examinations/x")
  expect(
    await screen.findByText("Tài khoản của bạn không có quyền mở trang này.")
  ).toBeInTheDocument()
  expect(api.count("GET /api/episodes/e/examinations")).toBe(0)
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
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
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

it("offers only an assessment order while no roadmap is approved", async () => {
  const api = open(
    me,
    [...doctorMay, "patients.therapy_orders.manage"],
    {},
    { ...noRoadmap, [ORDER]: { status: 201, body: { order: assessment } } }
  )
  const user = userEvent.setup()

  expect(
    await screen.findByText(/nên chỉ chỉ định lượng giá được/)
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: "Chỉ định tập" })
  ).not.toBeInTheDocument()
  const assess = screen.getAllByRole("button", { name: "Chỉ định lượng giá" })
  await user.click(assess[0])
  const dialog = await screen.findByRole("dialog", {
    name: "Chỉ định lượng giá",
  })
  await user.click(within(dialog).getByRole("button", { name: "Chỉ định" }))

  await waitFor(() => expect(api.count(ORDER)).toBe(1))
  expect(api.requests.find(({ route }) => route === ORDER)?.body).toMatchObject(
    { kind: "assessment" }
  )
})

it("completes the visit when the Enter key saves the examination", async () => {
  const api = open(me, [...doctorMay, "patients.therapy_orders.manage"])
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await user.click(
    screen.getByRole("button", { name: "Lưu và chỉ định lượng giá" })
  )
  expect(api.count(SAVE)).toBe(0)
  const newStroke = screen.getByRole("radiogroup", {
    name: "Có nghi đột quỵ mới không?",
  })
  expect(newStroke).toHaveAttribute("aria-invalid", "true")
  expect(newStroke).toHaveAccessibleDescription("Hãy chọn Có hoặc Không.")
  expect(screen.getByLabelText(stageReason)).toHaveAttribute(
    "aria-invalid",
    "true"
  )
  expect(screen.getByText("Hãy chọn giai đoạn lâm sàng.")).toBeInTheDocument()

  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
  expect(newStroke).not.toHaveAttribute("aria-invalid")
  expect(screen.queryByText(/^Hãy /)).not.toBeInTheDocument()
  await user.type(screen.getByLabelText("Chẩn đoán"), "{Enter}")
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    visit_id: "v",
  })
})

it("orders an assessment once a first diagnosis is known", async () => {
  const api = open(
    me,
    [...doctorMay, "patients.therapy_orders.manage"],
    {},
    {
      ...noRoadmap,
      "GET /api/episodes/e/examinations": {
        body: { examinations: [], fitness_in_force: null },
      },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  const assess = screen.getByRole("button", {
    name: "Lưu và chỉ định lượng giá",
  })
  const diagnosis = screen.getByLabelText("Chẩn đoán")
  expect(screen.queryByText(/^Hãy /)).not.toBeInTheDocument()
  await user.click(assess)
  expect(diagnosis).toHaveFocus()
  expect(diagnosis).toHaveAccessibleDescription("Hãy nhập chẩn đoán.")
  expect(
    screen.getAllByText(/^Hãy /).map((shown) => shown.textContent)
  ).toEqual(["Hãy nhập chẩn đoán.", "Hãy chọn Có hoặc Không."])
  expect(api.count(SAVE)).toBe(0)

  await user.type(diagnosis, "Stroke")
  expect(diagnosis).not.toHaveAttribute("aria-invalid")
  await pick("Có nghi đột quỵ mới không?", "Không")
  await user.click(assess)
  await screen.findByRole("dialog", { name: "Chỉ định lượng giá" })
  const sent = api.requests.find(({ route }) => route === SAVE)?.body
  expect(sent).toMatchObject({ diagnosis: "Stroke", is_diagnosis_only: true })
  expect(sent).not.toHaveProperty("visit_id")
})

it("marks a wrong score that a diagnosis alone would send", async () => {
  const api = open(
    me,
    [...doctorMay, "patients.therapy_orders.manage"],
    {},
    {
      ...noRoadmap,
      "GET /api/episodes/e/examinations": {
        body: { examinations: [], fitness_in_force: null },
      },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await user.type(screen.getByLabelText("Chẩn đoán"), "Stroke")
  await pick("Có nghi đột quỵ mới không?", "Không")
  const score = screen.getByLabelText("NIHSS, 0–42")
  await user.type(score, "99")
  await user.click(
    screen.getByRole("button", { name: "Lưu và chỉ định lượng giá" })
  )
  expect(score).toHaveAttribute("aria-invalid", "true")
  expect(score).toHaveFocus()
  expect(api.count(SAVE)).toBe(0)
})

it("treats a stroke of yesterday as fresh when nobody knows the hour", async () => {
  const api = open(other, doctorMay)
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  await user.click(screen.getByRole("checkbox", { name: "Không rõ giờ" }))
  const yesterday = addDays(clinicToday(), -1)
  const onset = screen.getByLabelText("Thời điểm khởi phát")
  await user.clear(onset)
  await user.type(onset, yesterday)
  expect(screen.getByRole("alert")).toHaveTextContent("Không rõ giờ khởi phát")

  await pick(/^Giai đoạn theo thời gian/, "Hồi phục sớm")
  expect(
    screen.getByText(/Bác sĩ chính sẽ xác nhận trước.*vẫn xử trí như cấp cứu/)
  ).toBeInTheDocument()
  await pick("Có nghi đột quỵ mới không?", "Không")
  await pick(/^Giai đoạn lâm sàng/, "Liệt cứng")
  await user.type(screen.getByLabelText(stageReason), "Stiff")
  const save = screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  await user.click(save)
  expect(api.count(SAVE)).toBe(0)
  await user.type(
    screen.getByLabelText("Lý do chọn giai đoạn khác với ngày khởi phát"),
    "Scan"
  )
  await user.click(save)
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    onset_at: new Date(`${yesterday}T00:00+07:00`).toISOString(),
    onset_hour_unknown: true,
    time_stage_override: "early_recovery",
    time_stage_reason: "Scan",
  })
})

it("marks an onset later than now", async () => {
  vi.useFakeTimers({ toFake: ["Date"] })
  vi.setSystemTime(new Date("2026-06-15T03:00:00Z"))
  const api = open(other, doctorMay)
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: "Khám mới" }))
  const onset = screen.getByLabelText("Thời điểm khởi phát")
  await user.clear(onset)
  await user.type(onset, "2026-06-15T23:00")
  await user.click(
    screen.getByRole("button", { name: "Lưu và hoàn tất lịch khám" })
  )
  expect(onset).toHaveAttribute("aria-invalid", "true")
  expect(api.count(SAVE)).toBe(0)
  vi.useRealTimers()
})

it("lets the main doctor use the goals a covering doctor proposed", async () => {
  const proposal = { ...goals, id: "p", status: "proposed", recorded_by: other }
  const api = open(
    me,
    doctorMay,
    {},
    {
      "GET /api/episodes/e/treatment-goals": {
        body: { treatment_goals: [proposal] },
      },
    }
  )
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "Dùng đề nghị này" })
  )
  const wish = screen.getByLabelText(/^Mong muốn của người bệnh hoặc/)
  expect(wish).toHaveValue("Walk to the market")
  await user.click(screen.getByRole("button", { name: "Lưu mục tiêu" }))
  await waitFor(() => expect(api.count(GOALS)).toBe(1))
  expect(api.requests.find(({ route }) => route === GOALS)?.body).toMatchObject(
    {
      patient_wish: "Walk to the market",
      goals: [
        {
          activity: "Walk 50 metres",
          measure: "Without help",
          review_on: "2099-03-01",
        },
      ],
    }
  )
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
  await userEvent.click(
    screen.getAllByRole("button", { name: /^Xem chi tiết chỉ định/ })[0]
  )
  expect(
    await screen.findByRole("button", { name: "Hủy chỉ định" })
  ).toBeInTheDocument()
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

it("asks whether the patient can decide before the examination", async () => {
  const ASSESS = "POST /api/patients/p/capacity-assessments"
  const patient = (isPending: boolean) => ({
    id: "p",
    full_name: "Some Patient",
    date_of_birth: "1960-01-31",
    decision_maker: {
      kind: isPending ? "nobody" : "patient",
      name: null,
      is_capacity_pending: isPending,
      may_consent_to_data: !isPending,
    },
    episodes: [{ id: "e", status: "admitted", closed_at: null, doctor: me }],
  })
  const details = { body: { patient: patient(true) } }
  const api = open(
    me,
    doctorMay,
    {},
    {
      "GET /api/patients/p": details,
      [ASSESS]: { status: 201 },
    }
  )
  await userEvent.click(await screen.findByRole("button", { name: "Khám mới" }))
  expect(screen.queryByLabelText("Chẩn đoán")).toBeNull()
  await userEvent.click(
    screen.getByRole("button", { name: "Cấp cứu, khám ngay" })
  )
  expect(await screen.findByLabelText("Chẩn đoán")).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Quay lại" }))

  await userEvent.click(await screen.findByRole("button", { name: "Khám mới" }))
  await pick("Người bệnh tự quyết được việc điều trị?", "Có")
  await userEvent.type(screen.getByLabelText("Lý do"), "Answers well")
  details.body.patient = patient(false)
  await userEvent.click(screen.getByRole("button", { name: "Lưu đánh giá" }))
  expect(await screen.findByLabelText("Chẩn đoán")).toBeInTheDocument()
  expect(
    api.requests.find(({ route }) => route === ASSESS)?.body
  ).toMatchObject({ can_decide: true, reason: "Answers well" })
})

it("marks an examination nobody here has opened, until it is opened", async () => {
  const api = open(
    me,
    doctorMay,
    {},
    {
      "GET /api/episodes/e/examinations": {
        body: {
          examinations: [{ ...last, is_unseen: true }],
          fitness_in_force: null,
        },
      },
      "PUT /api/examinations/x/view": { status: 204 },
    }
  )
  expect(await screen.findByText("Chưa xem:")).toBeInTheDocument()
  expect(api.count("PUT /api/examinations/x/view")).toBe(0)
  await userEvent.click(
    screen.getByRole("button", { name: /^Xem chi tiết lần khám/ })
  )
  await waitFor(() => expect(api.count("PUT /api/examinations/x/view")).toBe(1))
})
