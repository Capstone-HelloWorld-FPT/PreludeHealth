import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
} from "@tanstack/react-router"
import { render, screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import type { Complaint } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ComplaintProgress } from "./complaint-progress"
import { ComplaintsPage } from "./complaints-page"
import { MyComplaints } from "./my-complaints"

const LIST = "GET /api/complaints?limit=50"
const DETAIL = "GET /api/complaints/c"
const ROUTE = "PUT /api/complaints/c/routing"
const MINE = "GET /api/me/complaints?limit=50"
const SEND = "POST /api/me/complaints"

const reduced: Complaint = {
  id: "c",
  channel: "phone",
  category: "clinical",
  received_on: "2026-01-05",
  ack_due_on: "2026-01-08",
  answer_due_on: "2026-01-14",
  extended_due_on: null,
  status: "received",
  is_overdue: false,
  needs_paper_answer: false,
  actions: [],
}

const details: NonNullable<Complaint["details"]> = {
  is_about_head: false,
  sender_name: "Some Sender",
  sender_phone: "0900000000",
  can_tell_in_app: false,
  content: "The session was too short",
  acknowledged_at: null,
  acknowledged_via: null,
  extension_reason: null,
  extension_told_via: null,
  answer: null,
  answered_at: null,
  answered_via: null,
  reroute_reason: null,
}

const pageOf = (...complaints: Array<Complaint>) => ({
  body: { complaints, next_cursor: null, calendar: "none" },
})

function open(
  permission: string,
  complaint: Complaint,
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
          { node: permission, allowed: true, source: { type: "role" } },
        ],
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    [LIST]: pageOf(complaint),
    [DETAIL]: { body: { complaint } },
    ...replies,
  })
  const root = createRootRoute()
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: "/complaints",
        component: ComplaintsPage,
      }),
    ]),
    history: createMemoryHistory({ initialEntries: ["/complaints"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

const openFirst = async () => {
  await userEvent.click(
    await screen.findByRole("button", { name: /Chuyên môn/ })
  )
  return screen.findByRole("dialog")
}

it("shows only the deadlines of a complaint that somebody else answers", async () => {
  open("complaints.receive", reduced)

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText("Chỉ người trả lời xem được nội dung.")
  ).toBeInTheDocument()
  expect(within(dialog).queryByText("Người gửi")).not.toBeInTheDocument()
  expect(
    within(dialog).queryByRole("button", { name: "Trả lời khiếu nại" })
  ).not.toBeInTheDocument()
})

it("lets only the reception record a complaint", async () => {
  open("complaints.manage", reduced)

  await screen.findByRole("button", { name: /Chuyên môn/ })
  expect(
    screen.getByText("Các hạn ở đây chưa trừ ngày nghỉ của phòng khám.")
  ).toBeInTheDocument()
  expect(
    screen.queryByRole("button", { name: "Ghi khiếu nại" })
  ).not.toBeInTheDocument()
})

it("warns who gets to read a clinical complaint before it is moved", async () => {
  const answerable: Complaint = {
    ...reduced,
    actions: ["acknowledge", "answer", "reroute", "extend"],
    details,
  }
  const api = open("complaints.clinical.answer", answerable, {
    [ROUTE]: { status: 204 },
  })

  const dialog = await openFirst()
  expect(await within(dialog).findByText(details.content)).toBeInTheDocument()
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Đổi loại khiếu nại" })
  )
  const warning = /lễ tân và người theo dõi khiếu nại đọc được nội dung/
  expect(within(dialog).queryByText(warning)).not.toBeInTheDocument()

  await userEvent.click(
    within(dialog).getByRole("radio", { name: "Hành chính" })
  )
  expect(within(dialog).getByText(warning)).toBeInTheDocument()
  await userEvent.type(
    within(dialog).getByLabelText("Lý do đổi loại"),
    "About a fee"
  )
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Đổi loại" })
  )

  await waitFor(() => expect(api.count(ROUTE)).toBe(1))
  expect(api.requests.find(({ route }) => route === ROUTE)?.body).toEqual({
    category: "administrative",
    is_about_head: false,
    reason: "About a fee",
  })
})

it("asks a sender whether it is about the head before sending", async () => {
  const api = stubApi({ [MINE]: pageOf(), [SEND]: { status: 201 } })
  renderWithClient(<MyComplaints />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Gửi khiếu nại" })
  )
  const dialog = await screen.findByRole("dialog")
  const send = within(dialog).getByRole("button", { name: "Gửi khiếu nại" })
  await userEvent.click(
    within(dialog).getByRole("radio", { name: "Chuyên môn" })
  )
  await userEvent.type(
    within(dialog).getByLabelText("Nội dung khiếu nại"),
    "Too short"
  )
  expect(send).toBeDisabled()

  await userEvent.click(within(dialog).getByRole("radio", { name: "Có" }))
  await userEvent.click(send)

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    category: "clinical",
    is_about_head: true,
    content: "Too short",
  })
})

it("shows a sender the answer to their complaint", async () => {
  const answered: Complaint = {
    ...reduced,
    status: "answered",
    details: { ...details, answer: "We will plan longer sessions" },
  }
  stubApi({ [MINE]: pageOf(answered) })
  renderWithClient(<MyComplaints />)

  await userEvent.click(
    await screen.findByRole("button", { name: /Bấm để đọc câu trả lời/ })
  )

  const dialog = within(await screen.findByRole("dialog"))
  expect(dialog.getByText("We will plan longer sessions")).toBeInTheDocument()
  expect(dialog.getByText("Đã trả lời")).toBeInTheDocument()
})

it.each([
  ["received", false, "Chờ phòng khám xác nhận", /^Chậm nhất/],
  ["acknowledged", false, "Đang xử lý", /^Chậm nhất/],
  ["acknowledged", true, "Đang xử lý", /^Đã quá hạn/],
] as const)(
  "shows where a complaint stands when it is %s and overdue is %s",
  (status, isOverdue, step, note) => {
    const complaint = { ...reduced, status, is_overdue: isOverdue }

    render(<ComplaintProgress complaint={complaint} />)

    const current = screen
      .getAllByRole("listitem")
      .filter((item) => item.getAttribute("aria-current") === "step")
    expect(current).toHaveLength(1)
    expect(within(current[0]).getByText(step)).toBeInTheDocument()
    expect(within(current[0]).getByText(note)).toBeInTheDocument()
  }
)

it("has no step left once a complaint is answered", () => {
  render(<ComplaintProgress complaint={{ ...reduced, status: "answered" }} />)

  const steps = screen.getAllByRole("listitem")
  expect(steps).toHaveLength(4)
  expect(screen.getAllByText("Đã xong")).toHaveLength(4)
})
