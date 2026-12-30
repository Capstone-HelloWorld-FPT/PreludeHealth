import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { addDays, clinicToday } from "@/features/home"
import type { Complaint } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { details, pageOf, reduced } from "./complaint-fixtures"
import { MyComplaints } from "./my-complaints"

const MINE = "GET /api/me/complaints?limit=50"
const SEND = "POST /api/me/complaints"

const waiting: Complaint = {
  ...reduced,
  channel: "app",
  status: "acknowledged",
  answer_due_on: addDays(clinicToday(), 9),
  details: {
    ...details,
    acknowledged_at: "2026-01-05T02:00:00Z",
    acknowledged_via: "app",
  },
}

async function openMine(complaint: Complaint) {
  stubApi({ [MINE]: pageOf(complaint) })
  renderWithClient(<MyComplaints />)
  await userEvent.click(
    await screen.findByRole("button", { name: /Xem chi tiết/ })
  )
  return within(await screen.findByRole("dialog"))
}

const sectionNamed = (dialog: ReturnType<typeof within>, name: string) =>
  within(dialog.getByRole("region", { name }))

it("says in the list which step a complaint is at and how long is left", async () => {
  stubApi({ [MINE]: pageOf(waiting) })
  renderWithClient(<MyComplaints />)

  const row = await screen.findByRole("listitem")
  expect(row).toHaveTextContent("Bước 3 trên 4: Đang xử lý, chậm nhất ngày")
  expect(row).toHaveTextContent("còn 9 ngày")
  expect(
    within(row).getByRole("button", {
      name: "Xem chi tiết khiếu nại gửi ngày 5/1: Chuyên môn",
    })
  ).toBeInTheDocument()
})

it("tells a sender who receives the complaint, by when and what they keep", async () => {
  const dialog = await openMine(waiting)

  expect(
    dialog.getByText(/Bước tiếp theo: Trưởng khoa trả lời bạn/)
  ).toBeInTheDocument()
  expect(dialog.getByText("Người nhận khiếu nại")).toBeInTheDocument()
  expect(dialog.getByText("Trưởng khoa")).toBeInTheDocument()
  expect(dialog.getByText(/còn 9 ngày/)).toBeInTheDocument()
  expect(
    dialog.getByText(/phải báo bạn lý do và ngày trả lời mới/)
  ).toBeInTheDocument()
  expect(dialog.queryByText(/Ai đọc được/)).not.toBeInTheDocument()
  const rights = sectionNamed(dialog, "Quyền của bạn")
  expect(rights.getByText(/khám và tập như bình thường/)).toBeInTheDocument()
  expect(rights.getByText(/khởi kiện/)).toBeInTheDocument()
})

it.each([
  [
    "clinical",
    true,
    "second_approver",
    "Người được giao trả lời thay. Trưởng khoa không đọc được khiếu nại này.",
  ],
  [
    "administrative",
    false,
    "admin",
    "Lễ tân và Quản trị của phòng khám. Quản trị trả lời bạn.",
  ],
] as const)(
  "names the receiver of a %s complaint about the head: %s",
  async (category, isAboutHead, role, receiver) => {
    const dialog = await openMine({
      ...waiting,
      category,
      details: {
        ...waiting.details!,
        is_about_head: isAboutHead,
        answering_role: role,
      },
    })

    expect(dialog.getByText(receiver)).toBeInTheDocument()
    expect(dialog.queryByText(/Người duyệt thứ hai/)).not.toBeInTheDocument()
  }
)

it.each([
  ["Ghi nhầm loại việc", true],
  [null, false],
])(
  "tells a sender why it was passed on when the reason is %s",
  async (reason, isReasonShown) => {
    const dialog = await openMine({
      ...waiting,
      category: "administrative",
      details: {
        ...waiting.details!,
        answering_role: "admin",
        rerouted_at: "2026-01-06T02:00:00Z",
        reroute_reason: reason,
      },
    })

    expect(Boolean(dialog.queryByText("Vì sao khiếu nại được chuyển"))).toBe(
      isReasonShown
    )
  }
)

it("says how late the clinic is", async () => {
  const dialog = await openMine({
    ...waiting,
    answer_due_on: addDays(clinicToday(), -2),
    is_overdue: true,
  })

  expect(dialog.getByText(/đã quá hạn 2 ngày/)).toBeInTheDocument()
  expect(dialog.getByText(/Phòng khám đã trễ hạn/)).toBeInTheDocument()
})

it("puts the answer in its own place, with who gave it", async () => {
  stubApi({
    [MINE]: pageOf({
      ...waiting,
      status: "answered",
      details: {
        ...waiting.details!,
        answer: "We will plan longer sessions",
        answered_at: "2026-01-07T02:00:00Z",
        answered_via: "app",
        answered_by: "Khánh Phạm",
        answered_by_title: "head",
      },
    }),
  })
  renderWithClient(<MyComplaints />)

  expect(await screen.findByRole("listitem")).toHaveTextContent(
    "Đã trả lời 7/1"
  )
  await userEvent.click(screen.getByRole("button", { name: /Xem chi tiết/ }))

  const dialog = within(await screen.findByRole("dialog"))
  const answer = sectionNamed(dialog, "Phòng khám trả lời bạn")
  expect(answer.getByText("We will plan longer sessions")).toBeInTheDocument()
  expect(answer.getByText(/Trưởng khoa Khánh Phạm/)).toBeInTheDocument()
  expect(dialog.getAllByText("Người nhận khiếu nại")).toHaveLength(1)
})

it("asks a sender whether it is about the head, and says what follows", async () => {
  const api = stubApi({ [MINE]: pageOf(), [SEND]: { status: 201 } })
  renderWithClient(<MyComplaints />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Gửi khiếu nại" })
  )
  const dialog = within(await screen.findByRole("dialog"))
  const send = dialog.getByRole("button", { name: "Gửi khiếu nại" })
  const after = sectionNamed(dialog, "Sau khi bạn gửi")
  expect(after.getByText(/trong tối đa 7 ngày làm việc/)).toBeInTheDocument()
  expect(after.queryByText("Người nhận khiếu nại:")).not.toBeInTheDocument()

  await userEvent.click(dialog.getByRole("radio", { name: "Chuyên môn" }))
  await userEvent.type(dialog.getByLabelText("Nội dung khiếu nại"), "Too short")
  expect(send).toBeDisabled()
  await userEvent.click(dialog.getByRole("radio", { name: "Có" }))

  expect(after.getByText("Người nhận khiếu nại:")).toBeInTheDocument()
  expect(
    after.getByText(/nếu phòng khám có giao người này/)
  ).toBeInTheDocument()
  await userEvent.click(send)

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    category: "clinical",
    is_about_head: true,
    content: "Too short",
  })
})
