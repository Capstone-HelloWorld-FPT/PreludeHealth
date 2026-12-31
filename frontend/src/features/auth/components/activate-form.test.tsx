import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { afterEach, expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ActivatePage } from "./activate-form"

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => (
    <a href="/">{children}</a>
  ),
}))

const ACTIVATE = "POST /api/auth/activation"

afterEach(() => {
  window.location.hash = ""
})

async function submit(password: string, repeated: string) {
  await userEvent.type(screen.getByLabelText(/^Mật khẩu/), password)
  await userEvent.type(screen.getByLabelText("Xác nhận mật khẩu"), repeated)
  await userEvent.click(
    screen.getByRole("button", { name: "Kích hoạt tài khoản" })
  )
}

it("sends the link's token with a password typed the same twice", async () => {
  window.location.hash = "#the-token"
  const api = stubApi({ [ACTIVATE]: { status: 204 } })
  renderWithClient(<ActivatePage />)

  await submit("long-enough", "different")
  expect(screen.getByRole("alert")).toHaveTextContent("không khớp")
  expect(api.requests).toEqual([])

  await userEvent.clear(screen.getByLabelText("Xác nhận mật khẩu"))
  await userEvent.clear(screen.getByLabelText(/^Mật khẩu/))
  await submit("long-enough", "long-enough")
  expect(await screen.findByText("Đã kích hoạt tài khoản")).toBeInTheDocument()
  expect(api.requests).toEqual([
    { route: ACTIVATE, body: { token: "the-token", password: "long-enough" } },
  ])
})

it("says so when the link lost its token", () => {
  renderWithClient(<ActivatePage />)
  expect(screen.getByRole("alert")).toHaveTextContent("thiếu mã kích hoạt")
})
