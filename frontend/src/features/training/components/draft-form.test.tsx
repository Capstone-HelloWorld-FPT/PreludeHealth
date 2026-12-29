import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import type { RoadmapItem } from "../api/training"
import { DraftForm } from "./draft-form"
import { ProposalDialog } from "./proposal-dialog"

const SAVE = "POST /api/episodes/e/roadmap-drafts"
const SEND = "POST /api/episodes/e/proposals"

const option = (body_region: string, name: string, change: object = {}) => ({
  technique_id: "lift",
  body_region,
  name,
  procedure_number: "53",
  reference: "Procedure 53",
  usual_time: "",
  group: "suitable",
  reasons: [],
  causes: [],
  not_stated: [],
  ...change,
})

const item = (body_region: RoadmapItem["body_region"], name: string) => ({
  id: `item-${body_region}`,
  technique_id: "lift",
  body_region,
  name,
  skill: "physical" as const,
  group: "suitable" as const,
  dose: "3 x 10",
  frequency: null,
  stop_signs: null,
  safety_note: null,
  is_home: false,
  home_days: [],
  home_times_per_day: null,
  home_support: null,
  home_stop_when: null,
  is_locked: false,
  citations: [],
})

function openDraft(last: Array<RoadmapItem> = []) {
  const api = stubApi({
    "GET /api/episodes/e/exercise-options": {
      body: {
        blocked: null,
        options: [
          option("left_arm", "Lifting, left arm"),
          option("right_leg", "Lifting, right leg"),
          option("right_arm", "Lifting, right arm", {
            group: "missing_data",
            reasons: ["Chưa rõ: Cơ lực (tay phải)."],
          }),
        ],
      },
    },
    [SAVE]: { status: 201, body: {} },
  })
  renderWithClient(<DraftForm episodeId="e" last={last} onClose={vi.fn()} />)
  return api
}

it("drafts one exercise for two limbs, each with its dose", async () => {
  const api = openDraft()
  await userEvent.click(
    await screen.findByRole("checkbox", { name: /left arm/ })
  )
  await userEvent.click(screen.getByRole("checkbox", { name: /right leg/ }))
  const [arm, leg] = screen.getAllByLabelText("Liều lượng")
  await userEvent.type(arm, "1 kg")
  await userEvent.type(leg, "3 kg")
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))

  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    items: [
      { technique_id: "lift", body_region: "left_arm", dose: "1 kg" },
      { technique_id: "lift", body_region: "right_leg", dose: "3 kg" },
    ],
  })
})

it("names the question that keeps an exercise from being chosen", async () => {
  openDraft()
  const choice = await screen.findByRole("checkbox", { name: /right arm/ })
  expect(choice).toHaveAttribute("aria-disabled", "true")
  const row = screen.getByText("Lifting, right arm").closest("li")
  expect(row).toHaveTextContent("Chưa rõ: Cơ lực (tay phải).")
  expect(row).toHaveTextContent("Quy trình 53")
  expect(row).toHaveTextContent("Thiếu dữ liệu")
})

it("asks for the limb that a therapist left to the doctor", async () => {
  openDraft([item("", "Lifting")])
  expect(
    await screen.findByText("Hãy chọn vùng tập cho bài: Lifting.")
  ).toBeInTheDocument()
  expect(screen.getByRole("button", { name: "Lưu bản nháp" })).toBeDisabled()
})

it("proposes an exercise for a limb that doesn't have it yet", async () => {
  const api = stubApi({
    "GET /api/exercises": {
      body: {
        exercises: [
          {
            id: "lift",
            name: "Lifting",
            is_active: true,
            body_regions: ["left_arm", "right_arm"],
          },
        ],
      },
    },
    [SEND]: { status: 201, body: {} },
  })
  renderWithClient(
    <ProposalDialog
      episodeId="e"
      items={[item("right_arm", "Lifting, right arm")]}
      onClose={vi.fn()}
    />
  )
  await userEvent.selectOptions(screen.getByLabelText("Thay đổi"), "Thêm")
  await screen.findByRole("option", { name: "Lifting" })
  await userEvent.selectOptions(screen.getByLabelText("Bài tập"), "Lifting")
  const limbs = within(screen.getByLabelText("Vùng tập"))
  expect(limbs.queryByRole("option", { name: "Tay phải" })).toBeNull()
  await userEvent.selectOptions(screen.getByLabelText("Vùng tập"), "Tay trái")
  await userEvent.type(screen.getByLabelText("Lý do"), "Stronger now")
  await userEvent.click(screen.getByRole("button", { name: "Gửi" }))

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    changes: [{ action: "add", technique_id: "lift", body_region: "left_arm" }],
  })
})
