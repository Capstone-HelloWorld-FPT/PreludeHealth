import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { DocumentSheet } from "./document-sheet"
import type { PdfDocument } from "../../types"

// The sheet only links elsewhere, so it doesn't need a real router...
vi.mock("@tanstack/react-router", () => ({
  Link: ({ children }: { children: React.ReactNode }) => (
    <a href="/">{children}</a>
  ),
}))

const PROCESS = "POST /api/documents/7/processing"

const pdf: PdfDocument = {
  id: 7,
  original_name: "guideline.pdf",
  size_bytes: 2048,
  page_count: 490,
  pages_done: 0,
  pages_read: [],
  from_page: null,
  to_page: null,
  pdf_title: "",
  pdf_author: "",
  pdf_creator: "",
  pdf_created_at: null,
  status: "uploaded",
  error: null,
  created_at: "2026-01-01T00:00:00Z",
}

const show = (changes: Partial<PdfDocument> = {}) => {
  const api = stubApi({ [PROCESS]: { status: 202 } })
  renderWithClient(
    <DocumentSheet document={{ ...pdf, ...changes }} onClose={vi.fn()} />
  )
  return api
}

it("reads only the chosen pages", async () => {
  const api = show()
  const user = userEvent.setup()
  const from = await screen.findByLabelText("Từ trang")
  const to = screen.getByLabelText("Đến trang")
  const button = screen.getByRole("button", { name: "Xử lý" })

  await user.clear(to)
  await user.type(to, "491")
  expect(button).toBeDisabled()

  await user.clear(from)
  await user.type(from, "17")
  await user.clear(to)
  await user.type(to, "20")
  await user.click(button)
  await waitFor(() => expect(api.count(PROCESS)).toBe(1))
  expect(api.requests.find(({ route }) => route === PROCESS)?.body).toEqual({
    from: 17,
    to: 20,
  })
})

it("offers the same pages again after a failure", async () => {
  show({ status: "failed", from_page: 17, to_page: 20, pages_done: 2 })
  expect(await screen.findByLabelText("Từ trang")).toHaveValue(17)
  expect(screen.getByLabelText("Đến trang")).toHaveValue(20)
  expect(screen.getByRole("button", { name: "Thử lại" })).toBeEnabled()
})

it("shows which pages were read, and fills in those that weren't", async () => {
  show({
    status: "ready",
    pages_done: 11,
    pages_read: [
      { from: 1, to: 10 },
      { from: 20, to: 20 },
    ],
  })
  const read = await screen.findByRole("group", { name: "Đã đọc" })
  expect(read).toHaveTextContent("1–1020")
  expect(screen.getByLabelText("Từ trang")).toHaveValue(11)
  expect(screen.getByLabelText("Đến trang")).toHaveValue(19)

  await userEvent.click(screen.getByRole("button", { name: "21–490" }))
  expect(screen.getByLabelText("Từ trang")).toHaveValue(21)
  expect(screen.getByLabelText("Đến trang")).toHaveValue(490)
})
