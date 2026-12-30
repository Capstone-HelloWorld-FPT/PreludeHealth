import { screen, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { Orders } from "./orders"
import { Scores } from "./scores"

const open = {
  id: "open",
  episode_id: "e",
  patient: { id: "p", full_name: "Some Patient", date_of_birth: null },
  kind: "assessment",
  skill: "physical",
  session_count: null,
  preferred_therapist: null,
  status: "waiting",
  therapist: null,
  doctor: { id: 1, full_name: "Main Doctor" },
  created_at: "2026-01-03T01:00:00Z",
  assigned_at: null,
  ended_at: null,
}
const done = {
  ...open,
  id: "done",
  status: "completed",
  therapist: { id: 2, full_name: "Some Therapist" },
  created_at: "2026-01-01T01:00:00Z",
  assigned_at: "2026-01-01T02:00:00Z",
  ended_at: "2026-01-02T02:30:00Z",
}
const score = (id: string, barthel: number, order: string | null) => ({
  id,
  barthel,
  fim: null,
  order_id: order,
  recorded_by: { id: 2, full_name: "Some Therapist" },
  recorded_by_title: "therapist",
  recorded_at: "2026-01-02T02:30:00Z",
})

function answer() {
  stubApi({
    "GET /api/therapy-orders?episode_id=e&limit=100": {
      body: { orders: [open, done] },
    },
    "GET /api/episodes/e/scores": {
      body: { scores: [score("new", 45, "done"), score("old", 35, null)] },
    },
  })
}

async function detailsOf(name: RegExp) {
  await userEvent.click(await screen.findByRole("button", { name }))
  return within(await screen.findByRole("dialog"))
}

const closeDetails = () =>
  userEvent.click(screen.getByRole("button", { name: "Đóng" }))

it("shows an open and a finished order in full", async () => {
  answer()
  renderWithClient(
    <Orders episodeId="e" mayScore={false} onAssess={() => {}} />
  )

  const waiting = await detailsOf(/^Xem chi tiết chỉ định .*03\/01\/2026/)
  expect(waiting.getByText("Bác sĩ Main Doctor")).toBeInTheDocument()
  expect(waiting.getByText("Chưa phân công")).toBeInTheDocument()
  expect(waiting.getByText("Chờ giao kỹ thuật viên")).toBeInTheDocument()
  expect(waiting.queryByText("Đã giao kỹ thuật viên")).not.toBeInTheDocument()
  expect(
    waiting.getByText("Đang chờ phân công kỹ thuật viên chấm điểm.")
  ).toBeInTheDocument()
  expect(
    waiting.getByRole("button", { name: "Hủy chỉ định" })
  ).toBeInTheDocument()
  await closeDetails()

  const finished = await detailsOf(/^Xem chi tiết chỉ định .*01\/01\/2026/)
  expect(finished.getByText("Barthel 45 trên 100")).toBeInTheDocument()
  expect(finished.getByText(/02\/01\/2026/)).toBeInTheDocument()
  expect(finished.queryByRole("button", { name: "Hủy chỉ định" })).toBeNull()
})

it("shows a score with what it changed since the one before", async () => {
  answer()
  renderWithClient(<Scores episodeId="e" isTherapist={false} />)

  const latest = await detailsOf(/Barthel 45$/)
  expect(latest.getByText("Không chấm")).toBeInTheDocument()
  expect(latest.getByText(/của Bác sĩ Main Doctor lúc/)).toBeInTheDocument()
  expect(latest.getByText("Barthel tăng 10 điểm")).toBeInTheDocument()
  await closeDetails()

  const first = await detailsOf(/Barthel 35$/)
  expect(first.getByText("Lần khám của bác sĩ")).toBeInTheDocument()
  expect(first.queryByText("So với lần chấm trước")).toBeNull()
})
