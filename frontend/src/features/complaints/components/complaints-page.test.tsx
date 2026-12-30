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

import { details, pageOf, reduced } from "./complaint-fixtures"
import { ComplaintProgress } from "./complaint-progress"
import { ComplaintsPage } from "./complaints-page"

const LIST = "GET /api/complaints?limit=50"
const DETAIL = "GET /api/complaints/c"
const ROUTE = "PUT /api/complaints/c/routing"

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
    await within(dialog).findByText(/Người được giao trả lời đọc được/)
  ).toBeInTheDocument()
  expect(
    within(dialog).queryByText("Người gửi khiếu nại")
  ).not.toBeInTheDocument()
  expect(
    within(dialog).queryByRole("button", { name: "Trả lời khiếu nại" })
  ).not.toBeInTheDocument()
})

it("shows the handler who may answer, who it is about and what happened", async () => {
  const answerable: Complaint = {
    ...reduced,
    answer_due_on: "2099-01-14",
    status: "acknowledged",
    details: {
      ...details,
      patient: {
        id: "p",
        full_name: "Child Patient",
        date_of_birth: "2000-01-01",
      },
      acknowledged_at: "2026-01-06T02:00:00Z",
      acknowledged_by: "Front Desk",
      acknowledged_via: "phone",
      handling: {
        answerers: [
          { name: "Head Doctor", title: "head", is_system_account: false },
          { name: "Top Admin", is_system_account: true },
        ],
        main_doctor: "Main Doctor",
        is_patient_sender: false,
        can_open_record: true,
        recorded_by: "Front Desk Writer",
      },
    },
  }
  open("complaints.clinical.answer", answerable)

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText(/Trưởng khoa Head Doctor/)
  ).toHaveTextContent("Top Admin")
  expect(within(dialog).getByText(/còn \d+ ngày/)).toBeInTheDocument()
  expect(
    within(dialog).getByText(/Child Patient, \d+ tuổi/)
  ).toBeInTheDocument()
  expect(
    within(dialog).getByText("Người trả lời khiếu nại")
  ).toBeInTheDocument()
  expect(within(dialog).getByText("Bác sĩ Main Doctor")).toBeInTheDocument()
  expect(within(dialog).queryByText("Nhận câu trả lời qua")).toBeNull()
  expect(
    within(dialog).getByRole("link", { name: "Mở hồ sơ người bệnh" })
  ).toHaveAttribute("href", "/patients/p")

  const history = within(dialog).getByRole("list", { name: "Quá trình xử lý" })
  const entries = within(history).getAllByRole("listitem")
  expect(within(dialog).getByText("Front Desk Writer")).toBeInTheDocument()
  expect(entries[0]).toHaveTextContent(
    /^Khiếu nại qua điện thoại.*Some Sender.*Ghi vào hệ thống lúc/
  )
  expect(entries[1]).toHaveTextContent("Phòng khám đã nhận")
})

it("shows the stage in a row without opening it, and nothing more", async () => {
  open("complaints.receive", reduced)

  const button = await screen.findByRole("button", {
    name: "Xem chi tiết khiếu nại nhận ngày 5/1: Chuyên môn",
  })
  const row = button.closest("li")!
  expect(row).toHaveTextContent("Bước 2 trên 4: Chờ phòng khám xác nhận")
  expect(row).not.toHaveTextContent(details.sender_name)
})

it("goes back from a step to the complaint without sending anything", async () => {
  const api = open("complaints.clinical.answer", {
    ...reduced,
    actions: ["answer"],
    details,
  })

  const dialog = await openFirst()
  await userEvent.click(
    await within(dialog).findByRole("button", { name: "Trả lời khiếu nại" })
  )
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Quay lại" })
  )

  expect(within(dialog).queryByLabelText("Câu trả lời")).not.toBeInTheDocument()
  expect(
    within(dialog).getByRole("button", { name: "Trả lời khiếu nại" })
  ).toBeInTheDocument()
  expect(api.requests.every(({ route }) => route.startsWith("GET"))).toBe(true)
})

it("names a sender who is the patient once, with who they are", async () => {
  open("complaints.clinical.answer", {
    ...reduced,
    actions: ["answer"],
    details: {
      ...details,
      patient: { id: "p", full_name: "Some Sender", date_of_birth: null },
      handling: {
        answerers: [],
        main_doctor: null,
        is_patient_sender: true,
        can_open_record: false,
        recorded_by: null,
      },
    },
  })

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText(
      "Some Sender (người bệnh), chưa ghi ngày sinh"
    )
  ).toBeInTheDocument()
  expect(within(dialog).queryByText("Người bệnh")).not.toBeInTheDocument()
  expect(within(dialog).getByText(details.sender_phone!)).toBeInTheDocument()
  expect(
    within(dialog).getByRole("region", { name: "Nội dung cửa sổ" })
  ).not.toContainElement(
    within(dialog).getByRole("button", { name: "Trả lời khiếu nại" })
  )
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
    channel: "app",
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
  expect(
    within(dialog).getByText(/bài tập làm người bệnh đau hơn/)
  ).toBeInTheDocument()
  expect(
    within(dialog).getByText(
      "Người gửi đọc được lý do này. Hãy viết để họ hiểu."
    )
  ).toBeInTheDocument()
  const warning = /Lễ tân và Quản trị đọc được nội dung/
  expect(within(dialog).queryByText(warning)).not.toBeInTheDocument()

  const unchanged = "Hãy chọn loại khác với loại hiện tại."
  expect(within(dialog).queryByText(unchanged)).not.toBeInTheDocument()
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Đổi loại" })
  )
  expect(within(dialog).getByText(unchanged)).toBeInTheDocument()
  expect(
    within(dialog).getByRole("radiogroup", { name: "Loại khiếu nại" })
  ).toHaveAttribute("aria-invalid", "true")
  expect(api.count(ROUTE)).toBe(0)

  await userEvent.click(
    within(dialog).getByRole("radio", { name: /^Hành chính/ })
  )
  expect(within(dialog).queryByText(unchanged)).not.toBeInTheDocument()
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

it("asks why when the answer goes another way than the sender chose", async () => {
  const route = "PUT /api/complaints/c/answer"
  const api = open(
    "complaints.clinical.answer",
    {
      ...reduced,
      actions: ["answer"],
      details: { ...details, wanted_via: "paper", wanted_contact: null },
    },
    { [route]: { status: 204 } }
  )

  const dialog = await openFirst()
  expect(
    await within(dialog).findByText("Văn bản, đến nhận tại quầy lễ tân")
  ).toBeInTheDocument()
  await userEvent.click(
    within(dialog).getByRole("button", { name: "Trả lời khiếu nại" })
  )
  expect(within(dialog).getByText(/tự in, ký và gửi thư/)).toBeInTheDocument()
  expect(
    within(dialog).queryByLabelText(/Vì sao không trả lời/)
  ).not.toBeInTheDocument()
  await userEvent.click(
    within(dialog).getByRole("radio", { name: "Điện thoại" })
  )
  expect(
    within(dialog).getByText(/chỉ lưu lại là đã trả lời qua điện thoại/)
  ).toBeInTheDocument()
  await userEvent.type(within(dialog).getByLabelText("Câu trả lời"), "Reply")
  const send = within(dialog).getByRole("button", { name: "Gửi câu trả lời" })
  await userEvent.click(send)
  expect(
    within(dialog).getByLabelText(/Vì sao không trả lời/)
  ).toHaveAccessibleDescription(/Hãy nhập lý do\./)
  expect(api.count(route)).toBe(0)
  await userEvent.type(
    within(dialog).getByLabelText(/Vì sao không trả lời/),
    "No letter needed"
  )
  await userEvent.click(send)

  await waitFor(() => expect(api.count(route)).toBe(1))
  expect(api.requests.find((it) => it.route === route)?.body).toMatchObject({
    told_via: "phone",
    other_via_reason: "No letter needed",
  })
})
