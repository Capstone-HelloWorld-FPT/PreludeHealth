import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ConfirmEmailPage } from "./confirm-email-page"

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => (
    <a href="/">{children}</a>
  ),
}))

const CONFIRM = "POST /api/auth/email-changes/confirmation"

afterEach(() => {
  window.location.hash = ""
})

it("confirms the new email with the link's token and the password", async () => {
  window.location.hash = "#the-token"
  const api = stubApi({ [CONFIRM]: { status: 204 } })
  renderWithClient(<ConfirmEmailPage />)
  await userEvent.type(screen.getByLabelText("Mật khẩu hiện tại"), "secret")
  await userEvent.click(screen.getByRole("button", { name: "Xác nhận" }))
  expect(await screen.findByText("Đã đổi email đăng nhập")).toBeInTheDocument()
  expect(api.requests).toEqual([
    { route: CONFIRM, body: { token: "the-token", password: "secret" } },
  ])
})
