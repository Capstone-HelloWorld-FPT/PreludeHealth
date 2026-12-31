import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { addDays, clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ClinicPage } from "./clinic-page"

const setting = (key: string, change: object) => ({
  key,
  label: key,
  kind: "clinical",
  value: null,
  suggested: null,
  effect: "must_set",
  choices: [],
  is_switch: false,
  ...change,
})

const clinicalOnly = ["clinic.clinical_settings.manage"]

function open(exercise: object = {}, nodes = clinicalOnly) {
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
    "GET /api/exercises": {
      body: {
        exercises: [
          {
            id: "x",
            code: "34",
            name: "Sitting up",
            reference: "Procedure 34",
            usual_time: "10 minutes",
            is_active: false,
            locks: ["A fracture"],
            too_early: [],
            cautions: [],
            not_stated: ["cautions"],
            procedure_number: "34",
            body_regions: [],
            prerequisites: [{ code: "33", name: "Rolling over" }],
            rules_version: 3,
            needs_new_review: false,
            reviewed_by: null,
            reviewed_at: null,
            ...exercise,
          },
        ],
      },
    },
    "GET /api/settings": {
      body: {
        settings: [
          setting("pressure", {}),
          setting("home", {
            suggested: false,
            effect: "default",
            is_switch: true,
          }),
          setting("sign_level_fatigue", {
            suggested: "attention",
            effect: "default",
            choices: ["note", "attention", "urgent"],
          }),
          setting("lock", { kind: "technical", value: 5 }),
          setting("terms_notice_days", { kind: "technical", value: 15 }),
        ],
      },
    },
    "PUT /api/exercises/x/review": {},
    "PUT /api/settings/pressure": {},
    "PUT /api/settings/home": {},
    "PUT /api/settings/sign_level_fatigue": {},
    "GET /api/clinic": { body: { clinic: null } },
    "PUT /api/clinic": {},
    "GET /api/terms": {
      body: {
        versions: [
          {
            version: 1,
            state: "in_force",
            content: "Old text",
            changes: null,
            effective_on: "2026-12-31",
            published_at: "2026-12-31T00:00:00Z",
          },
        ],
      },
    },
    "POST /api/terms": { status: 201 },
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: ClinicPage }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

it("approves an exercise after showing its rules", async () => {
  const api = open()
  await userEvent.click(await screen.findByText("Sitting up"))
  expect(screen.getByText("A fracture")).toBeInTheDocument()
  expect(screen.getByText("Rolling over")).toBeInTheDocument()
  const cautions = screen.getByText("Cần thận trọng khi").parentElement
  const tooEarly = screen.getByText("Chưa phù hợp khi").parentElement
  expect(cautions).toHaveTextContent("Tài liệu không ghi")
  expect(tooEarly).toHaveTextContent("–")
  await userEvent.click(screen.getByRole("button", { name: "Duyệt" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/exercises/x/review",
      body: { approved: true, rules_version: 3 },
    })
  )
})

it("asks for a new approval once the rules changed", async () => {
  const api = open({ is_active: true, needs_new_review: true })
  await userEvent.click(
    await screen.findByText("Quy tắc đã đổi, cần duyệt lại")
  )
  expect(screen.getByRole("button", { name: "Ngừng sử dụng" })).toBeEnabled()
  await userEvent.click(screen.getByRole("button", { name: "Duyệt lại" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/exercises/x/review",
      body: { approved: true, rules_version: 3 },
    })
  )
})

it("saves a number, and wants a reason once a value applies", async () => {
  const api = open()
  await userEvent.click(
    await screen.findByRole("button", { name: /pressure.*Chưa đặt/ })
  )
  expect(screen.queryByLabelText("Lý do thay đổi")).not.toBeInTheDocument()
  await userEvent.type(screen.getByLabelText("Giá trị"), "160")
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/settings/pressure",
      body: { value: 160 },
    })
  )

  await userEvent.click(
    await screen.findByRole("button", { name: /home.*Không/ })
  )
  await userEvent.selectOptions(screen.getByLabelText("Giá trị"), "Có")
  await userEvent.type(screen.getByLabelText("Lý do thay đổi"), "Safe")
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/settings/home",
      body: { value: true, reason: "Safe" },
    })
  )
  expect(screen.queryByText("lock")).not.toBeInTheDocument()
})

it("changes the level of a sign, but never of an emergency", async () => {
  const api = open()
  await userEvent.click(
    await screen.findByRole("button", { name: /Mệt, mỏi.*Cần chú ý/ })
  )
  expect(screen.getByText("Nói khó")).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: /Nói khó/ })
  ).not.toBeInTheDocument()
  await userEvent.selectOptions(
    screen.getByLabelText("Giá trị"),
    "Chỉ ghi nhận"
  )
  await userEvent.type(screen.getByLabelText("Lý do thay đổi"), "Usual")
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/settings/sign_level_fatigue",
      body: { value: "note", reason: "Usual" },
    })
  )
})

it("saves the clinic's details with a hospital nearby", async () => {
  const api = open({}, ["clinic.settings.manage"])
  await userEvent.click(
    await screen.findByRole("button", { name: "Nhập thông tin" })
  )
  const type = (label: string, text: string) =>
    userEvent.type(screen.getByLabelText(label), text)
  await type("Tên phòng khám", "Clinic")
  await type("Số giấy phép hoạt động", "01")
  await type("Phạm vi hoạt động chuyên môn", "Rehab")
  await type("Điện thoại", "028 1234 5678")
  await type("Điện thoại trực", "0900 000 001")
  await userEvent.click(
    screen.getByRole("button", { name: "Thêm bệnh viện gần" })
  )
  await type("Tên bệnh viện", "Hospital")
  await type("Điện thoại bệnh viện", "123")
  expect(screen.getByLabelText("Điện thoại bệnh viện")).toBeInvalid()
  await type("Điện thoại bệnh viện", "45678")
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/clinic",
      body: {
        name: "Clinic",
        license_no: "01",
        scope: "Rehab",
        phone: "028 1234 5678",
        duty_phone: "0900 000 001",
        nearby_hospitals: [{ name: "Hospital", phone: "12345678" }],
      },
    })
  )
})

it("publishes new terms only with enough notice", async () => {
  const api = open({}, ["clinic.settings.manage"])
  await userEvent.click(
    await screen.findByRole("button", { name: "Công bố bản mới" })
  )
  const day = screen.getByLabelText("Ngày áp dụng")
  await userEvent.type(screen.getByLabelText("Toàn văn"), " and more")
  await userEvent.type(screen.getByLabelText("Nội dung thay đổi"), "More")
  await waitFor(() =>
    expect(day).toHaveAttribute("min", addDays(clinicToday(), 15))
  )
  fireEvent.change(day, { target: { value: addDays(clinicToday(), 14) } })
  expect(day).toBeInvalid()
  fireEvent.change(day, { target: { value: addDays(clinicToday(), 15) } })
  await userEvent.click(screen.getByRole("button", { name: "Công bố" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "POST /api/terms",
      body: {
        client_key: expect.any(String),
        content: "Old text and more",
        changes: "More",
        effective_on: addDays(clinicToday(), 15),
      },
    })
  )
})
