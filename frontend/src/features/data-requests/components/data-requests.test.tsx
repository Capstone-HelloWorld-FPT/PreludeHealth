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

import type { DataRequest } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { DataRequestsPage } from "./data-requests-page"
import { MyDataRequests } from "./my-data-requests"

const LIST = "GET /api/data-requests?limit=50"
const DETAIL = "GET /api/data-requests/r"
const ANSWER = "PUT /api/data-requests/r/answer"
const MINE = "GET /api/me/data-requests?limit=50"
const OPTIONS = "GET /api/me/data-requests/options"
const SEND = "POST /api/me/data-requests"

const reduced: DataRequest = {
  id: "r",
  channel: "app",
  subject: "patient",
  kind: "erase",
  about: "files",
  received_on: "2026-01-05",
  ack_due_on: "2026-01-07",
  due_on: "2026-01-24",
  needs_outside_party: false,
  extended_due_on: null,
  status: "received",
  handler: "admin",
  is_overdue: false,
  actions: [],
  extendable_until: null,
}

const details: NonNullable<DataRequest["details"]> = {
  requester_kind: "patient",
  requester_name: "Some Requester",
  can_tell_in_app: true,
  content: "Please remove my picture",
  plan: null,
  acknowledged_at: null,
  acknowledged_via: null,
  extension_reason: null,
  extension_told_via: null,
  outcome: null,
  answer: null,
  answered_at: null,
  answered_via: null,
  handler_reason: null,
  handler_role: "admin",
  handler_changed_at: null,
  handler_changed_by: null,
  acknowledged_by: null,
  extended_at: null,
  answered_by: null,
  sent_at: "2026-01-05T02:00:00Z",
  kept: [
    {
      code: "medical_record",
      name: "Bệnh án",
      reason: "Phải lưu 10 năm.",
      basis: "Thông tư về lưu trữ hồ sơ.",
    },
  ],
  erased: [],
  erasable: ["avatar"],
}

const pageOf = (...requests: Array<DataRequest>) => ({
  body: { data_requests: requests, next_cursor: null },
})

function open(
  request: DataRequest,
  replies: Parameters<typeof stubApi>[0] = {}
) {
  const api = stubApi({
    "GET /api/auth/me": {
      body: {
        account: {
          id: 7,
          first_name: "Test",
          last_name: "User",
          full_name: "Test User",
          email: "user@example.test",
          email_verified_at: "2026-01-01T00:00:00Z",
        },
      },
    },
    "GET /api/me/roles": {
      body: {
        permissions: [
          {
            node: "data_requests.manage",
            allowed: true,
            source: { type: "role" },
          },
        ],
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    [LIST]: pageOf(request),
    [DETAIL]: { body: { data_request: request } },
    ...replies,
  })
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/data-requests",
        component: DataRequestsPage,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/data-requests"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

const openFirst = async () => {
  await userEvent.click(
    await screen.findByRole("button", { name: /Xóa dữ liệu/ })
  )
  return screen.findByRole("dialog")
}

const requestsOf = (
  patients: Array<{
    id: string
    kind: "patient" | "representative"
    doctor?: string
  }>
) =>
  stubApi({
    [MINE]: pageOf(),
    [OPTIONS]: {
      body: {
        acknowledge_working_days: 2,
        allowances: [],
        patients: patients.map(({ id, kind, doctor }) => ({
          patient: { id, full_name: "Child Patient" },
          requester_kind: kind,
          main_doctor: doctor,
        })),
      },
    },
    [SEND]: { status: 201 },
  })

it("offers only the account to somebody who may not ask about a patient", async () => {
  requestsOf([])
  renderWithClient(<MyDataRequests />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Gửi yêu cầu" })
  )
  const dialog = await screen.findByRole("dialog")
  const whose = within(dialog).getByLabelText("Yêu cầu về dữ liệu của ai")
  expect(
    within(whose)
      .getAllByRole("option")
      .map((option) => option.textContent)
  ).toEqual(["Tài khoản của tôi"])
  expect(
    within(dialog).queryByRole("radio", { name: "Hồ sơ khám và điều trị" })
  ).not.toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: "Báo sai họ tên, ngày sinh" })
  ).not.toBeInTheDocument()
})

it("sends a correction of the name about the patient that the server offered", async () => {
  const api = requestsOf([{ id: "p", kind: "representative" }])
  renderWithClient(<MyDataRequests />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Báo sai họ tên, ngày sinh" })
  )
  const dialog = await screen.findByRole("dialog")
  await userEvent.type(
    within(dialog).getByLabelText("Nội dung yêu cầu"),
    "The name is misspelt"
  )
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Gửi yêu cầu" })
  )

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    subject: "patient",
    patient_id: "p",
    kind: "correct",
    about: "administrative",
    details: "The name is misspelt",
  })
})

it("names the main doctor before a request about their care is sent", async () => {
  requestsOf([{ id: "p", kind: "patient", doctor: "Minh Nguyễn" }])
  renderWithClient(<MyDataRequests />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Gửi yêu cầu" })
  )
  const dialog = within(await screen.findByRole("dialog"))
  await userEvent.click(
    dialog.getByRole("radio", { name: "Hồ sơ khám và điều trị" })
  )

  expect(
    dialog.getAllByText("Minh Nguyễn (bác sĩ phụ trách chính)")
  ).toHaveLength(2)
})

it("names the main doctor to staff and counts the days left", async () => {
  open({
    ...reduced,
    about: "clinical",
    handler: "main_doctor",
    status: "received",
    ack_due_on: "2099-01-02",
    due_on: "2099-01-09",
    details: {
      ...details,
      handler_role: "main_doctor",
      main_doctor: "Minh Nguyễn",
    },
  })

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText("Minh Nguyễn (bác sĩ phụ trách chính)")
  ).toBeInTheDocument()
  expect(
    within(dialog).getByRole("list", { name: "Tiến trình yêu cầu" })
  ).toBeInTheDocument()
  expect(within(dialog).getByText(/^2\/1, còn \d+ ngày$/)).toBeInTheDocument()
  expect(within(dialog).getByText(/^9\/1, còn \d+ ngày$/)).toBeInTheDocument()
})

it("shows only the deadlines of a request that somebody else handles", async () => {
  open({ ...reduced, about: "clinical", handler: "main_doctor" })

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText(/Người xử lý yêu cầu đọc được/)
  ).toBeInTheDocument()
  expect(
    within(dialog).queryByText("Người gửi yêu cầu")
  ).not.toBeInTheDocument()
  expect(
    within(dialog).queryByRole("button", { name: "Trả lời yêu cầu" })
  ).not.toBeInTheDocument()
})

it("shows what an erasure keeps, and never calls it done in full", async () => {
  const api = open(
    { ...reduced, actions: ["answer"], details },
    { [ANSWER]: { status: 204 } }
  )

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText("Some Requester (người bệnh)")
  ).toBeInTheDocument()
  await userEvent.click(
    await within(dialog).findByRole("button", { name: "Trả lời yêu cầu" })
  )
  expect(within(dialog).getByText("Bệnh án")).toBeInTheDocument()
  expect(within(dialog).getByText("Phải lưu 10 năm.")).toBeInTheDocument()
  expect(
    within(dialog).queryByRole("radio", { name: "Đã làm" })
  ).not.toBeInTheDocument()

  await userEvent.click(
    within(dialog).getByRole("radio", { name: "Làm một phần" })
  )
  await userEvent.click(within(dialog).getByRole("checkbox"))
  await userEvent.type(within(dialog).getByLabelText("Câu trả lời"), "Done")
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Gửi câu trả lời" })
  )

  await waitFor(() => expect(api.count(ANSWER)).toBe(1))
  expect(api.requests.find(({ route }) => route === ANSWER)?.body).toEqual({
    outcome: "partly_done",
    answer: "Done",
    told_via: "app",
    erase: ["avatar"],
  })
})

it("has no button to extend once the server offers none", async () => {
  open({
    ...reduced,
    actions: ["answer"],
    extended_due_on: "2026-02-10",
    details,
  })

  const dialog = await openFirst()
  expect(
    await within(dialog).findByRole("button", { name: "Trả lời yêu cầu" })
  ).toBeInTheDocument()
  expect(
    within(dialog).queryByRole("button", { name: "Dời hạn làm xong" })
  ).not.toBeInTheDocument()
})
