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

const factOf = (dialog: ReturnType<typeof within>, label: string) =>
  dialog.getByText(label, { selector: "dt" }).nextElementSibling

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
  expect(factOf(dialog, "Người nhận khiếu nại")).toHaveTextContent(
    "Trưởng khoa"
  )
  expect(factOf(dialog, "Người trả lời")).toHaveTextContent("Trưởng khoa")
  expect(dialog.getByText(/còn 9 ngày/)).toBeInTheDocument()
  expect(
    dialog.getByText(/phải báo bạn lý do và hạn trả lời mới/)
  ).toBeInTheDocument()
  expect(dialog.queryByText(/Ai đọc được/)).not.toBeInTheDocument()
  const rights = sectionNamed(dialog, "Quyền của bạn")
  expect(rights.getByText(/khám và tập như bình thường/)).toBeInTheDocument()
  expect(rights.getByText(/khởi kiện/)).toBeInTheDocument()
})

it.each([
  ["clinical", true, "second_approver", null, "Người được giao trả lời thay"],
  [
    "administrative",
    false,
    "admin",
    "Lễ tân và Quản trị của phòng khám",
    "Quản trị của phòng khám",
  ],
  ["clinical", true, "nobody", null, "Phòng khám trả lời bằng văn bản"],
] as const)(
  "names who receives and answers a %s complaint, about the head %s, by %s",
  async (category, isAboutHead, role, receiver, answerer) => {
    const dialog = await openMine({
      ...waiting,
      category,
      details: {
        ...waiting.details!,
        is_about_head: isAboutHead,
        answering_role: role,
      },
    })

    const received = dialog.queryByText("Người nhận khiếu nại")
    expect(received?.nextElementSibling?.textContent ?? null).toBe(receiver)
    expect(factOf(dialog, "Người trả lời")).toHaveTextContent(answerer)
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
    expect(
      dialog.getByText("Chuyển cho Quản trị của phòng khám")
    ).toBeInTheDocument()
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
        acknowledged_by: "Diệp Phạm",
        acknowledged_by_title: "reception",
        acknowledged_via: "phone",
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
  expect(answer.queryByText(/Khánh Phạm/)).not.toBeInTheDocument()
  expect(factOf(dialog, "Người trả lời")).toHaveTextContent(
    "Trưởng khoa Khánh Phạm"
  )
  const steps = within(
    dialog.getByRole("list", { name: "Các bước đã qua" })
  ).getAllByRole("listitem")
  expect(steps[0]).toHaveTextContent(/^Khiếu nại qua ứng dụng.{10,20}$/)
  expect(steps[1]).toHaveTextContent(/^Phòng khám đã nhận.*Lễ tân Diệp Phạm$/)
  expect(steps[1]).not.toHaveTextContent(/điện thoại|ứng dụng/)
  expect(steps[2]).toHaveTextContent(
    /^Trưởng khoa Khánh Phạm đã trả lời.*Qua ứng dụng$/
  )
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
  expect(after.queryByText("Người nhận khiếu nại")).not.toBeInTheDocument()

  expect(dialog.queryByText(/^Ví dụ:/)).not.toBeInTheDocument()
  await userEvent.click(dialog.getByRole("radio", { name: /^Hành chính/ }))
  expect(dialog.getByText(/không đăng nhập được/)).toBeInTheDocument()
  await userEvent.click(dialog.getByRole("radio", { name: /^Chuyên môn/ }))
  expect(dialog.getByText(/bài tập làm bạn đau hơn/)).toBeInTheDocument()
  await userEvent.click(send)
  expect(dialog.getByText("Hãy chọn Có hoặc Không.")).toBeInTheDocument()
  expect(dialog.getByText("Hãy nhập nội dung khiếu nại.")).toBeInTheDocument()
  expect(dialog.queryByText("Hãy chọn loại khiếu nại.")).toBeNull()
  expect(api.count(SEND)).toBe(0)
  await userEvent.type(dialog.getByLabelText("Nội dung khiếu nại"), "Too short")
  await userEvent.click(dialog.getByRole("radio", { name: "Có" }))

  expect(after.queryByText("Người nhận khiếu nại")).not.toBeInTheDocument()
  expect(after.queryByText("Người trả lời")).not.toBeInTheDocument()
  expect(after.getByText(/^Phòng khám trả lời bạn trong/)).toBeInTheDocument()
  expect(dialog.queryByText(/Phòng khám gọi vào số/)).not.toBeInTheDocument()
  await userEvent.click(dialog.getByRole("radio", { name: "Ứng dụng" }))
  expect(dialog.getByText(/khi phòng khám trả lời/)).toBeInTheDocument()
  await userEvent.click(dialog.getByRole("radio", { name: "Điện thoại" }))
  expect(dialog.getByText(/Phòng khám gọi vào số/)).toBeInTheDocument()
  expect(dialog.queryByText(/khi phòng khám trả lời/)).not.toBeInTheDocument()
  await userEvent.click(send)
  expect(
    dialog.getByText("Hãy nhập số điện thoại đúng, gồm 8 đến 15 chữ số.")
  ).toBeInTheDocument()
  const phone = dialog.getByLabelText("Số điện thoại để phòng khám gọi")
  await userEvent.type(phone, "abc")
  await userEvent.click(send)
  expect(phone).toHaveAttribute("aria-invalid", "true")
  expect(phone).toHaveFocus()
  expect(api.count(SEND)).toBe(0)
  await userEvent.clear(phone)
  await userEvent.type(phone, "091-234 5678")
  await userEvent.click(send)

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    category: "clinical",
    is_about_head: true,
    content: "Too short",
    wanted_via: "phone",
    wanted_contact: "091-234 5678",
  })
})
