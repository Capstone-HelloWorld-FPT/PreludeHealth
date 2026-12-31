import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { clinicToday } from "@/features/home"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { PracticeReports } from "./practice-reports"

const LIST = "GET /api/practice-reports"

const report = {
  id: "r1",
  staff: { id: 7, full_name: "Trần Bình" },
  kind: "left",
  due_on: "2020-01-01",
  created_at: "2020-01-01T00:00:00Z",
}

it("shows what is overdue and records the day it was reported", async () => {
  const api = stubApi({
    [LIST]: { body: { practice_reports: [report] } },
    "PUT /api/practice-reports/r1": { status: 204 },
  })
  renderWithClient(<PracticeReports />)
  expect(await screen.findByText("Trần Bình")).toBeInTheDocument()
  expect(screen.getByText(/Hạn 01\/01\/2020, đã quá hạn/)).toBeInTheDocument()

  await userEvent.click(screen.getByRole("button", { name: "Đã báo" }))
  await waitFor(() => expect(api.count(LIST)).toBe(2))
  expect(api.requests).toContainEqual({
    route: "PUT /api/practice-reports/r1",
    body: { reported_on: clinicToday() },
  })
})

it("stays hidden from whoever may not manage roles", async () => {
  const api = stubApi({ [LIST]: { status: 403 } })
  const { container } = renderWithClient(<PracticeReports />)
  await waitFor(() => expect(api.count(LIST)).toBe(1))
  expect(container).toBeEmptyDOMElement()
})
