import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { NewTerms } from "./new-terms"
import { TermsPage } from "./terms-page"

vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => (
    <a href="/">{children}</a>
  ),
}))

const DUE = "GET /api/terms/acceptance"
const ACCEPT = "PUT /api/terms/acceptance"
const version = (number: number, state: string) => ({
  version: number,
  state,
  content: `Tài khoản\nNội dung bản ${number}`,
  changes: number > 1 ? `Thay đổi của bản ${number}` : null,
  effective_on: "2027-01-20",
  published_at: "2027-01-01T00:00:00Z",
})

it("covers the page until the new terms are accepted", async () => {
  const replies = {
    [DUE]: { body: { terms: version(2, "in_force") as object | null } },
    [ACCEPT]: { status: 204 },
  }
  const api = stubApi(replies)
  renderWithClient(<NewTerms />)

  expect(await screen.findByText("Thay đổi của bản 2")).toBeInTheDocument()
  const accept = screen.getByRole("button", { name: "Đồng ý và tiếp tục" })
  expect(accept).toBeDisabled()
  await userEvent.click(screen.getByRole("checkbox"))
  replies[DUE].body.terms = null
  await userEvent.click(accept)

  await waitFor(() => expect(accept).not.toBeInTheDocument())
  expect(api.requests).toContainEqual({ route: ACCEPT, body: { version: 2 } })
})

it("shows the terms in force, and lets anybody open the others", async () => {
  stubApi({
    "GET /api/terms": {
      body: {
        versions: [
          version(3, "upcoming"),
          version(2, "in_force"),
          version(1, "past"),
        ],
      },
    },
  })
  renderWithClient(<TermsPage />)

  expect(await screen.findByText("Nội dung bản 2")).toBeInTheDocument()
  expect(screen.getByText("Thay đổi của bản 3")).toBeInTheDocument()
  expect(screen.queryByText("Nội dung bản 1")).toBeNull()
  await userEvent.click(screen.getByRole("button", { name: /^Phiên bản 1/ }))
  expect(await screen.findByText("Nội dung bản 1")).toBeInTheDocument()
})
