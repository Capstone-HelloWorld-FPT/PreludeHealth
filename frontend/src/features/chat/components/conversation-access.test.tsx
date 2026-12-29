import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { Conversation } from "./conversation"
import { EmergencyNotice } from "./emergency-notice"

it("turns the question box off and says how to turn it on", async () => {
  stubApi({
    "GET /api/chat/availability": {
      body: { may_ask: false, reason: "not_agreed", patients: [] },
    },
  })
  renderWithClient(<Conversation />)

  expect(
    await screen.findByText(/Hãy bật ở phần đồng ý dữ liệu/)
  ).toBeInTheDocument()
  expect(screen.getByRole("textbox", { name: "Câu hỏi" })).toBeDisabled()
})

it("asks a relative of several patients whom they are asking about", async () => {
  const patient = (id: string, name: string) => ({
    id,
    full_name: name,
    may_ask_about: id === "a",
    reason: id === "a" ? null : "not_shared",
    groups: [],
  })
  stubApi({
    "GET /api/chat/availability": {
      body: {
        may_ask: true,
        reason: null,
        patients: [patient("a", "First Patient"), patient("b", "Second One")],
      },
    },
  })
  renderWithClient(<Conversation />)

  await userEvent.click(
    await screen.findByRole("radio", { name: "Second One" })
  )

  expect(screen.getByText(/chưa chia sẻ quyền hỏi đáp AI/)).toBeInTheDocument()
})

it("keeps the emergency number on screen when the clinic can't be told", async () => {
  const api = stubApi({ "POST /api/chat/emergency-signs": { status: 500 } })
  renderWithClient(<EmergencyNotice symptoms={["face_droop"]} />)

  expect(screen.getByRole("link", { name: "Gọi 113 ngay" })).toBeInTheDocument()
  await userEvent.click(await screen.findByRole("button", { name: "Gửi lại" }))

  expect(screen.getByRole("link", { name: "Gọi 113 ngay" })).toBeInTheDocument()
  expect(api.count("POST /api/chat/emergency-signs")).toBe(2)
  expect(api.requests[1].body).toEqual(api.requests[0].body)
})
