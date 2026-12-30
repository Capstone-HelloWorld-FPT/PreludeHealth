import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { PatientsPage } from "./patients-page"

const LIST = "GET /api/patients?limit=50"
const doctor = { id: 5, full_name: "Doctor Five" }

const patient = (id: string, name: string, episodes: Array<unknown> = []) => ({
  id,
  full_name: name,
  first_name: name,
  middle_name: null,
  last_name: "",
  date_of_birth: "1960-01-31",
  biological_sex: "male",
  phone: "0900000001",
  contact_name: null,
  contact_kind: null,
  uses_app: false,
  has_account: false,
  episodes,
})
const treated = [
  { id: "e", status: "admitted", admitted_at: "2026-01-01", doctor },
]

function open(
  permissions: Array<string>,
  replies: Parameters<typeof stubApi>[0] = {}
) {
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
    [LIST]: {
      body: {
        patients: [
          patient("a", "First Patient"),
          patient("b", "Treated Patient", treated),
        ],
        next_cursor: null,
      },
    },
    ...replies,
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: PatientsPage }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

it("registers a patient, then goes on to their doctor and first visit", async () => {
  const registered = patient("c", "Third Patient")
  const slot = {
    staff: doctor,
    shift_id: "s",
    starts_at: "2026-01-02T01:00:00Z",
    ends_at: "2026-01-02T01:30:00Z",
  }
  const api = open(
    [
      "patients.view",
      "patients.create",
      "appointments.staff.assign",
      "appointments.manage",
    ],
    {
      "POST /api/patients": { status: 201, body: { patient: registered } },
      "GET /api/doctors": {
        body: {
          doctors: [
            { ...doctor, patients: 1, max_patients: 2, is_working: true },
            {
              id: 6,
              full_name: "Full Doctor",
              patients: 2,
              max_patients: 2,
              is_working: true,
            },
          ],
        },
      },
      "POST /api/patients/c/episodes": {
        status: 201,
        body: { patient: { ...registered, episodes: treated } },
      },
      [`GET /api/free-slots?date=${clinicToday()}&staff_id=5`]: {
        body: { slots: [slot] },
      },
      "POST /api/visits": { status: 201 },
    }
  )
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: /^Thêm/ }))
  const dialog = within(await screen.findByRole("dialog"))
  await user.type(dialog.getByLabelText("Họ"), "Patient")
  await user.type(dialog.getByLabelText("Tên"), "Third")
  await user.type(dialog.getByLabelText("Ngày sinh"), "1960-01-31")
  await user.selectOptions(dialog.getByLabelText("Giới tính"), "male")
  await user.click(dialog.getByRole("button", { name: "Đăng ký" }))

  expect(await dialog.findByRole("radio", { name: /Full/ })).toBeDisabled()
  await user.click(dialog.getByRole("radio", { name: /Doctor Five/ }))
  await user.type(dialog.getByLabelText(/^Mã chẩn đoán/), "i63")
  await user.click(dialog.getByRole("button", { name: "Bắt đầu điều trị" }))

  await dialog.findByRole("button", { name: "08:00" })
  await user.click(dialog.getByRole("button", { name: "Quay lại" }))
  expect(dialog.getByText("Bác sĩ chính")).toBeInTheDocument()
  expect(dialog.queryByLabelText("Họ")).not.toBeInTheDocument()
  expect(
    api.requests.filter(({ route }) => route.startsWith("POST /api/patients"))
  ).toHaveLength(2)

  await user.click(dialog.getByRole("button", { name: "Đặt lịch khám" }))
  await user.click(await dialog.findByRole("button", { name: "08:00" }))
  await user.click(dialog.getByRole("button", { name: "Đặt lịch" }))

  const sent = (route: string) =>
    api.requests.find((request) => request.route === route)?.body
  await expect
    .poll(() => sent("POST /api/visits"))
    .toMatchObject({
      patient_id: "c",
      episode_id: "e",
      kind: "first",
      shift_id: "s",
      starts_at: slot.starts_at,
    })
  expect(sent("POST /api/patients")).toMatchObject({
    first_name: "Third",
    phone: null,
    uses_app: false,
  })
  expect(sent("POST /api/patients/c/episodes")).toMatchObject({
    doctor_id: 5,
    condition_code: "I63",
  })
})

it("registers a child who came alone, without using the application", async () => {
  const child = patient("c", "Some Child")
  const api = open(["patients.view", "patients.create"], {
    "POST /api/patients": { status: 201, body: { patient: child } },
  })
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: /^Thêm/ }))
  await user.type(screen.getByLabelText("Họ"), "Child")
  await user.type(screen.getByLabelText("Tên"), "Some")
  await user.selectOptions(screen.getByLabelText("Giới tính"), "male")
  await user.type(screen.getByLabelText("Ngày sinh"), clinicToday())
  expect(screen.getByText(/Trưởng khoa quyết định/)).toBeInTheDocument()
  expect(
    screen.getByRole("checkbox", { name: "Đồng ý dùng ứng dụng" })
  ).toHaveAttribute("aria-disabled", "true")

  await user.click(screen.getByRole("checkbox", { name: "Có người đi cùng" }))
  expect(screen.queryByText(/Trưởng khoa quyết định/)).toBeNull()
  await user.type(screen.getByLabelText("Tên người đi cùng"), "Neighbour")
  await user.click(screen.getByRole("radio", { name: /^Người giúp/ }))
  expect(screen.getByText(/Trưởng khoa quyết định/)).toBeInTheDocument()
  await user.click(screen.getByRole("button", { name: "Đăng ký" }))
  await waitFor(() => expect(api.count("POST /api/patients")).toBe(1))
  expect(
    api.requests.find(({ route }) => route === "POST /api/patients")?.body
  ).toMatchObject({
    contact_name: "Neighbour",
    contact_kind: "volunteer",
    uses_app: false,
  })
})

it("offers the papers that fit the representative, and keeps the one before", async () => {
  const ASSIGN = "POST /api/patients/a/representatives"
  const api = open(["patients.view", "patients.update"], {
    "GET /api/patients/a": {
      body: {
        patient: {
          ...patient("a", "First Patient"),
          decision_maker: {
            kind: "representative",
            name: "Old One",
            is_capacity_pending: false,
            may_consent_to_data: false,
          },
        },
      },
    },
    "GET /api/patients/a/representatives": {
      body: {
        representatives: [
          { id: "r", full_name: "Old One", has_papers: true, ended_at: null },
        ],
      },
    },
    "GET /api/representatives/r/identity": { status: 404 },
    "POST /api/representative-paper-files": {
      status: 201,
      body: { file_id: "paper" },
    },
    "POST /api/identity-paper-files": {
      status: 201,
      body: { file_id: "identity" },
    },
    [ASSIGN]: { status: 201 },
  })
  const user = userEvent.setup()
  await user.click(await screen.findByRole("button", { name: /^First/ }))
  const dialog = within(await screen.findByRole("dialog"))
  expect(
    await dialog.findByText("Old One (người đại diện)")
  ).toBeInTheDocument()
  await user.click(dialog.getByRole("button", { name: "Người đại diện" }))
  expect(await dialog.findByText(/Old One vẫn là/)).toBeInTheDocument()
  vi.spyOn(window, "open").mockReturnValue(null)
  await user.click(dialog.getByRole("button", { name: "Xem giấy tờ tùy thân" }))
  await waitFor(() =>
    expect(api.count("GET /api/representatives/r/identity")).toBe(1)
  )

  const paper = dialog.getByLabelText("Giấy tờ chứng minh")
  expect(within(paper).getAllByRole("option")).toHaveLength(1)
  await user.selectOptions(dialog.getByLabelText("Loại đại diện"), "legal")
  expect(
    within(paper).queryByRole("option", { name: "Giấy khai sinh" })
  ).toBeNull()
  await user.selectOptions(paper, "court_decision")
  const save = dialog.getByRole("button", { name: "Lưu người đại diện" })
  await user.click(save)
  expect(dialog.getByText("Hãy nhập họ tên.")).toBeInTheDocument()
  expect(
    dialog.getByText("Hãy chọn ảnh giấy tờ chứng minh.")
  ).toBeInTheDocument()
  for (const tick of dialog.getAllByRole("checkbox")) {
    expect(tick).toHaveAttribute("aria-invalid", "true")
  }
  expect(api.count(ASSIGN)).toBe(0)
  await user.type(dialog.getByLabelText("Họ tên người đại diện"), "New One")
  await user.type(dialog.getByLabelText("Ngày sinh"), "1980-01-31")
  const photo = new File(["x"], "paper.png", { type: "image/png" })
  for (const label of ["Ảnh giấy tờ chứng minh", /^Ảnh giấy tờ tùy thân/]) {
    const input = dialog.getByLabelText(label)
    await user.upload(input, photo)
    Object.assign(input, { checkValidity: () => true })
  }
  for (const tick of dialog.getAllByRole("checkbox")) await user.click(tick)
  await user.click(save)
  await waitFor(() => expect(api.count(ASSIGN)).toBe(1))
  expect(
    api.requests.find(({ route }) => route === ASSIGN)?.body
  ).toMatchObject({
    replaces_id: "r",
    kind: "legal",
    paper_kind: "court_decision",
    paper_file_id: "paper",
    identity_file_id: "identity",
  })
})

it("groups patients, and shows a therapist nothing to change", async () => {
  open(["patients.roadmaps.view"])
  expect(
    await screen.findByRole("heading", { name: /Chưa có bác sĩ chính/ })
  ).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: /^Thêm/ })).toBeNull()
  await userEvent.click(screen.getByRole("button", { name: /^Treated/ }))
  const dialog = within(await screen.findByRole("dialog"))
  expect(dialog.getByText("Bác sĩ Doctor Five")).toBeInTheDocument()
  expect(dialog.queryByRole("button", { name: /Sửa|Đặt|Chọn/ })).toBeNull()
})

it.each([
  ["patients.roadmaps.view", "Người bệnh của tôi"],
  ["patients.view", "Danh sách người bệnh"],
])("says whose patients %s lists", async (permission, title) => {
  open([permission])

  const heading = await screen.findByRole("heading", { level: 1, name: title })

  expect(heading).toBeInTheDocument()
  expect(screen.getByRole("link", { name: "Người bệnh" })).toBeInTheDocument()
  expect(await screen.findAllByText("Bác sĩ Doctor Five")).not.toHaveLength(0)
})
