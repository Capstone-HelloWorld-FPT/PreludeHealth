import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ForgotPasswordPage } from "./forgot-password-form"

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => (
    <a href="/">{children}</a>
  ),
}))

const ASK = "POST /api/auth/password-resets"
const RESET = "POST /api/auth/password-resets/confirmation"

it("asks for a code by email, then sets the new password with it", async () => {
  const api = stubApi({ [ASK]: { status: 204 }, [RESET]: { status: 204 } })
  renderWithClient(<ForgotPasswordPage />)

  await userEvent.type(screen.getByLabelText("Email"), "person@example.test")
  await userEvent.click(screen.getByRole("button", { name: "Gửi mã" }))

  await userEvent.type(await screen.findByLabelText("Mã trong email"), "123456")
  await userEvent.type(screen.getByLabelText(/^Mật khẩu mới/), "long-enough")
  await userEvent.type(
    screen.getByLabelText("Xác nhận mật khẩu"),
    "long-enough"
  )
  await userEvent.click(
    screen.getByRole("button", { name: "Đặt lại mật khẩu" })
  )

  expect(await screen.findByText("Đã đặt lại mật khẩu")).toBeInTheDocument()
  expect(api.requests).toEqual([
    { route: ASK, body: { email: "person@example.test" } },
    {
      route: RESET,
      body: {
        email: "person@example.test",
        code: "123456",
        password: "long-enough",
      },
    },
  ])
})
