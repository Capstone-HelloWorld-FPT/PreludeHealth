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
  await userEvent.type(screen.getByLabelText(/^Mật khẩu mới/), password)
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
  await userEvent.clear(screen.getByLabelText(/^Mật khẩu mới/))
  await submit("long-enough", "long-enough")
  expect(await screen.findByText("Đã kích hoạt tài khoản")).toBeInTheDocument()
  expect(api.requests).toEqual([
    {
      route: ACTIVATE,
      body: {
        token: "the-token",
        password: "long-enough",
        accepts_terms: false,
      },
    },
  ])
})

it("asks for the terms when the API wants them", async () => {
  window.location.hash = "#the-token"
  const api = stubApi({
    [ACTIVATE]: {
      status: 422,
      body: {
        errors: [
          { location: "body.accepts_terms", message: "Hãy đồng ý điều khoản." },
        ],
      },
    },
  })
  renderWithClient(<ActivatePage />)
  expect(screen.queryByRole("checkbox")).toBeNull()

  await submit("long-enough", "long-enough")
  await userEvent.click(await screen.findByRole("checkbox"))
  await userEvent.click(
    screen.getByRole("button", { name: "Kích hoạt tài khoản" })
  )
  expect(api.requests.at(-1)?.body).toMatchObject({ accepts_terms: true })
})

it("says so when the link lost its token", () => {
  renderWithClient(<ActivatePage />)
  expect(screen.getByRole("alert")).toHaveTextContent("thiếu mã")
})
