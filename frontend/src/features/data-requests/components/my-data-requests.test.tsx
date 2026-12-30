import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import type { DataRequest } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { MyDataRequests } from "./my-data-requests"

const MINE = "GET /api/me/data-requests?limit=50"
const OPTIONS = "GET /api/me/data-requests/options"

const details: NonNullable<DataRequest["details"]> = {
  requester_kind: "patient",
  requester_name: "Some Requester",
  can_tell_in_app: true,
  content: "Please send me my records",
  plan: "We will prepare a copy",
  acknowledged_at: "2026-01-06T02:00:00Z",
  acknowledged_by: "Doctor One",
  acknowledged_via: "app",
  extended_at: null,
  extension_reason: null,
  extension_told_via: null,
  outcome: null,
  answer: null,
  answered_at: null,
  answered_by: null,
  answered_via: null,
  handler_reason: null,
  handler_role: "main_doctor",
  handler_changed_at: null,
  handler_changed_by: null,
  sent_at: "2026-01-05T02:00:00Z",
  kept: [],
  erased: [],
  erasable: [],
}

const request: DataRequest = {
  id: "r",
  channel: "app",
  subject: "patient",
  kind: "provide",
  about: "clinical",
  received_on: "2026-01-05",
  ack_due_on: "2026-01-07",
  due_on: "2099-01-24",
  needs_outside_party: false,
  extended_due_on: null,
  status: "in_progress",
  handler: "main_doctor",
  is_overdue: false,
  actions: [],
  extendable_until: null,
  details,
}

async function openFirst(mine: DataRequest) {
  stubApi({
    [MINE]: { body: { data_requests: [mine], next_cursor: null } },
    [OPTIONS]: {
      body: {
        acknowledge_working_days: 2,
        allowances: [],
        patients: [],
      },
    },
  })
  renderWithClient(<MyDataRequests />)

  await userEvent.click(
    await screen.findByRole("button", { name: /Xem chi tiết/ })
  )
  return within(await screen.findByRole("dialog"))
}

const factOf = (dialog: ReturnType<typeof within>, label: string) =>
  dialog.getByText(label, { selector: "dt" }).nextElementSibling

it("names the main doctor who handles an open request", async () => {
  const dialog = await openFirst({
    ...request,
    details: { ...details, main_doctor: "Minh Nguyễn" },
  })

  expect(
    dialog.getByText(/^Bước tiếp theo: Bác sĩ Minh Nguyễn làm xong/)
  ).toBeInTheDocument()
  for (const label of ["Người nhận yêu cầu", "Người trả lời"]) {
    expect(factOf(dialog, label)).toHaveTextContent(
      "Minh Nguyễn (bác sĩ phụ trách chính)"
    )
  }
})

it("says who receives an open request and what they will do", async () => {
  const dialog = await openFirst(request)

  expect(
    dialog.getByText(/phòng khám làm xong và trả lời bạn chậm nhất/)
  ).toBeInTheDocument()
  expect(factOf(dialog, "Người nhận yêu cầu")).toHaveTextContent(
    "Bác sĩ chính của người bệnh"
  )
  expect(factOf(dialog, "Người trả lời")).toHaveTextContent(
    "Bác sĩ chính của người bệnh"
  )
  expect(dialog.getByText("We will prepare a copy")).toBeInTheDocument()
  expect(dialog.getByText("Please send me my records")).toBeInTheDocument()
  expect(dialog.queryByText(/Ai đọc được/)).not.toBeInTheDocument()
  expect(
    dialog.getByText(/bạn làm đơn bằng văn bản tại phòng khám/)
  ).toBeInTheDocument()
  expect(dialog.queryByText("Phòng khám trả lời bạn")).not.toBeInTheDocument()
})

it("puts the answer and its writer first once the clinic has answered", async () => {
  const dialog = await openFirst({
    ...request,
    status: "answered",
    details: {
      ...details,
      outcome: "done",
      answer: "The copy is ready",
      answered_at: "2026-01-09T02:00:00Z",
      answered_by: "Doctor One",
      answered_via: "app",
    },
  })

  expect(dialog.getByText("Phòng khám trả lời bạn")).toBeInTheDocument()
  expect(dialog.getByText("The copy is ready")).toBeInTheDocument()
  expect(factOf(dialog, "Người trả lời")).toHaveTextContent("Doctor One")
  expect(dialog.getByText("Yêu cầu qua ứng dụng")).toBeInTheDocument()
  expect(dialog.getByText("Doctor One đã trả lời")).toBeInTheDocument()
  expect(dialog.queryByText("Hạn làm xong")).not.toBeInTheDocument()
})

it("shows the new due day and why the clinic needs it", async () => {
  const dialog = await openFirst({
    ...request,
    extended_due_on: "2099-02-10",
    details: {
      ...details,
      extension_reason: "The archive is slow",
      extension_told_via: "app",
      extended_at: "2026-01-08T02:00:00Z",
    },
  })

  expect(dialog.getByText("Hạn làm xong mới")).toBeInTheDocument()
  expect(
    dialog.getByText("Phòng khám dời hạn làm xong tới ngày 10/2")
  ).toBeInTheDocument()
  expect(dialog.getAllByText(/The archive is slow/).length).toBeGreaterThan(0)
  expect(dialog.getByText(/không được dời thêm/)).toBeInTheDocument()
})

it("says why a former representative no longer reads the request", async () => {
  const dialog = await openFirst({ ...request, details: undefined })

  expect(dialog.getByText(/không còn là người đại diện/)).toBeInTheDocument()
  expect(
    dialog.queryByText("Please send me my records")
  ).not.toBeInTheDocument()
  expect(dialog.queryByText("We will prepare a copy")).not.toBeInTheDocument()
})

it("tells before sending who handles the request and by when", async () => {
  stubApi({
    [MINE]: { body: { data_requests: [], next_cursor: null } },
    [OPTIONS]: {
      body: {
        acknowledge_working_days: 2,
        allowances: [
          {
            kind: "access",
            answer_days: 10,
            answer_days_with_outside_party: 15,
            extension_days: 5,
          },
        ],
        patients: [],
      },
    },
  })
  renderWithClient(<MyDataRequests />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Gửi yêu cầu" })
  )
  const dialog = within(await screen.findByRole("dialog"))
  const after = dialog.getByRole("region", { name: "Sau khi bạn gửi" })
  expect(after).toHaveTextContent("trong 2 ngày làm việc")
  expect(after).toHaveTextContent("Hạn làm xong tùy loại yêu cầu")
})

it("shows the day the desk received it, not when it was typed in", async () => {
  const dialog = await openFirst({
    ...request,
    channel: "counter",
    received_on: "2025-11-30",
  })

  expect(factOf(dialog, "Gửi yêu cầu qua")).toHaveTextContent(
    "Quầy lễ tân, ngày 30/11/2025"
  )
  const sending = dialog.getByText("Yêu cầu tại quầy").closest("li")
  expect(sending).toHaveTextContent("30/11/2025")
  expect(sending).not.toHaveTextContent("05/01/2026")
})
