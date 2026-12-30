import { screen, waitFor, within } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import type { Patient } from "@/features/patients"

import type { RoadmapItem } from "../api/training"
import { DraftForm } from "./draft-form"
import { RoadmapSection } from "./roadmap-section"
import { ProposalDialog } from "./proposal-dialog"

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }))

const SAVE = "POST /api/episodes/e/roadmap-drafts"
const SEND = "POST /api/episodes/e/proposals"
const ASK = "POST /api/episodes/e/roadmap-suggestions"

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
  needs_self_check: false,
  prerequisites: [],
  step: 1,
  has_order_basis: false,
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
  is_doctor_added: true,
  is_self_checked: false,
  origin: "doctor" as const,
})

function openDraft(last: Array<RoadmapItem> = [], change: object = {}) {
  const api = stubApi({
    "GET /api/episodes/e/exercise-options": {
      body: {
        missing: [],
        carried_items: [],
        options: [
          option("left_arm", "Lifting, left arm"),
          option("right_leg", "Lifting, right leg"),
          option("right_arm", "Lifting, right arm", {
            group: "missing_data",
            reasons: ["Chưa rõ: Cơ lực (tay phải)."],
          }),
        ],
        ...change,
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
  const api = openDraft([item("", "Lifting")])
  expect(
    await screen.findByText("Hãy chọn vùng tập cho bài: Lifting.")
  ).toBeInTheDocument()
  expect(screen.queryByText("Hãy chọn ít nhất một bài tập.")).toBeNull()
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))
  expect(screen.getByText("Hãy chọn ít nhất một bài tập.")).toBeInTheDocument()
  expect(api.count(SAVE)).toBe(0)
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
  await userEvent.selectOptions(
    screen.getByLabelText("Muốn thay đổi gì"),
    "Thêm"
  )
  await screen.findByRole("option", { name: "Lifting" })
  await userEvent.click(
    screen.getByRole("button", { name: "Gửi bác sĩ chính" })
  )
  expect(screen.getByText("Hãy chọn bài tập.")).toBeInTheDocument()
  expect(screen.getByLabelText("Bài tập")).toHaveFocus()
  expect(api.count(SEND)).toBe(0)
  await userEvent.selectOptions(screen.getByLabelText("Bài tập"), "Lifting")
  const limbs = within(screen.getByLabelText("Vùng tập"))
  expect(limbs.queryByRole("option", { name: "Tay phải" })).toBeNull()
  await userEvent.selectOptions(screen.getByLabelText("Vùng tập"), "Tay trái")
  await userEvent.type(screen.getByLabelText("Lý do"), "Stronger now")
  await userEvent.click(
    screen.getByRole("button", { name: "Gửi bác sĩ chính" })
  )

  await waitFor(() => expect(api.count(SEND)).toBe(1))
  expect(api.requests.find(({ route }) => route === SEND)?.body).toMatchObject({
    changes: [{ action: "add", technique_id: "lift", body_region: "left_arm" }],
  })
})

it("lists everything that is missing before drafting", async () => {
  openDraft([], {
    missing: [
      { code: "stage_proposed", message: "The stage waits for you." },
      { code: "barthel_missing", message: "There is no score yet." },
    ],
  })
  expect(
    await screen.findByText("The stage waits for you.")
  ).toBeInTheDocument()
  expect(screen.getByText("There is no score yet.")).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Lưu bản nháp" })).toBeNull()
})

const balance = {
  options: [
    option("", "Sitting", { technique_id: "sit", has_order_basis: true }),
    option("", "Standing", {
      technique_id: "stand",
      prerequisites: ["sit"],
      step: 2,
      has_order_basis: true,
    }),
    option("", "Pool", {
      technique_id: "pool",
      group: "caution",
      needs_self_check: true,
    }),
  ],
}

it("warns about an order against the guideline, and may follow it", async () => {
  const api = openDraft([], balance)
  await userEvent.click(
    await screen.findByRole("checkbox", { name: /Standing/ })
  )
  await userEvent.click(screen.getByRole("checkbox", { name: /Sitting/ }))
  expect(screen.getByRole("alert")).toHaveTextContent(
    "Standing đang xếp trước Sitting."
  )
  expect(screen.getByRole("button", { name: "Lưu bản nháp" })).toBeEnabled()

  await userEvent.click(screen.getByRole("button", { name: "Xếp theo gợi ý" }))
  expect(screen.queryByRole("alert")).toBeNull()
  await userEvent.click(
    screen.getByRole("button", { name: "Đưa Standing lên trước" })
  )
  expect(screen.getByRole("alert")).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    items: [{ technique_id: "stand" }, { technique_id: "sit" }],
  })
})

it("asks the doctor to check an exercise that no rule covers", async () => {
  const api = openDraft([], balance)
  await userEvent.click(await screen.findByRole("checkbox", { name: /Pool/ }))
  const order = within(screen.getByRole("region", { name: "Thứ tự tập" }))
  expect(order.getByRole("listitem")).toHaveTextContent("Bác sĩ tự thêm")
  await userEvent.click(
    screen.getByRole("checkbox", { name: "Đã tự kiểm chống chỉ định" })
  )
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    items: [{ technique_id: "pool", is_self_checked: true }],
  })
})

it("starts from what an outdated draft had", async () => {
  openDraft([item("left_arm", "Lifting, left arm")], {
    carried_items: [
      { ...item("right_leg", "Lifting, right leg"), dose: "2 kg" },
    ],
  })
  expect(await screen.findByLabelText("Liều lượng")).toHaveValue("2 kg")
  expect(screen.getByText(/Đã điền lại/)).toBeInTheDocument()
})

it("keeps a home exercise with no days empty, not every day", async () => {
  const api = openDraft([
    { ...item("left_arm", "Lifting, left arm"), is_home: true },
  ])
  expect(await screen.findByRole("button", { name: "T2" })).toHaveAttribute(
    "aria-pressed",
    "false"
  )
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))
  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    items: [{ home_days: [] }],
  })
})

it("saves twice in a row, each time over the latest version", async () => {
  const draft = (id: string, versionNo: number) => ({
    id,
    version_no: versionNo,
    status: "draft",
    items: [item("left_arm", "Lifting, left arm")],
    created_at: "2026-12-29T08:00:00Z",
  })
  const versions = { body: { versions: [draft("v1", 1)] } }
  const api = stubApi({
    "GET /api/episodes/e/roadmap": {
      body: { roadmap: null, is_treatment_agreed: false },
    },
    "GET /api/episodes/e/roadmap-versions": versions,
    "GET /api/episodes/e/exercise-options": {
      body: {
        missing: [],
        carried_items: [],
        options: [option("left_arm", "Lifting, left arm")],
      },
    },
    "PUT /api/roadmap-versions/v1/items": { body: {} },
    "PUT /api/roadmap-versions/v2/items": { body: {} },
  })
  const answer = fetch
  vi.stubGlobal("fetch", async (path: string, init?: RequestInit) => {
    if (path.endsWith("/roadmap-versions")) {
      await new Promise((resolve) => setTimeout(resolve, 100))
    }
    return answer(path, init)
  })
  renderWithClient(
    <RoadmapSection
      patient={{ id: "p" } as Patient}
      episodeId="e"
      doctorId={1}
      accountId={1}
      nodes={["patients.roadmaps.approve"]}
    />
  )

  await userEvent.click(await screen.findByRole("button", { name: "Sửa" }))
  const saveDraft = { name: "Lưu bản nháp" }
  const firstSave = await screen.findByRole("button", saveDraft)
  versions.body.versions = [draft("v2", 2)]
  await userEvent.click(firstSave)
  await userEvent.click(await screen.findByRole("button", { name: "Sửa" }))
  await userEvent.click(await screen.findByRole("button", saveDraft))
  await waitFor(() =>
    expect(api.count("PUT /api/roadmap-versions/v2/items")).toBe(1)
  )
  expect(api.count("PUT /api/roadmap-versions/v1/items")).toBe(1)
})

const notAgreed =
  "Người bệnh chưa đồng ý cho AI gợi ý bài tập. Hãy lập lộ trình bằng tay."

const oneExercise = {
  body: {
    missing: [],
    carried_items: [],
    options: [option("left_arm", "Lifting, left arm")],
  },
}

it("says why AI can't help and keeps the form for drafting by hand", async () => {
  const api = stubApi({
    "GET /api/episodes/e/exercise-options": oneExercise,
    [ASK]: { status: 409, body: { detail: notAgreed } },
    [SAVE]: { status: 201, body: {} },
  })
  renderWithClient(<DraftForm episodeId="e" last={[]} onClose={vi.fn()} />)

  await userEvent.click(
    await screen.findByRole("button", { name: "Nhờ AI gợi ý" })
  )
  expect(await screen.findByText(notAgreed)).toBeInTheDocument()
  await userEvent.click(screen.getByRole("checkbox", { name: /left arm/ }))
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))

  await waitFor(() => expect(api.count(SAVE)).toBe(1))
})

function openSection() {
  const versions = { body: { versions: [] as Array<object> } }
  const api = stubApi({
    "GET /api/episodes/e/roadmap": {
      body: { roadmap: null, is_treatment_agreed: false },
    },
    "GET /api/episodes/e/roadmap-versions": versions,
    "GET /api/episodes/e/exercise-options": oneExercise,
    [ASK]: { status: 201, body: {} },
  })
  const suggest = () => {
    versions.body.versions = [
      {
        id: "v1",
        version_no: 1,
        status: "draft",
        created_at: "2026-12-30T08:00:00Z",
        items: [
          {
            ...item("left_arm", "Lifting, left arm"),
            dose: null,
            origin: "ai",
            ai_reason: "Fits this stage.",
          },
        ],
        dropped_suggestions: [{ name: "Walking", reason: "no_citation" }],
      },
    ]
  }
  renderWithClient(
    <RoadmapSection
      patient={{ id: "p" } as Patient}
      episodeId="e"
      doctorId={1}
      accountId={1}
      nodes={["patients.roadmaps.approve"]}
    />
  )
  return { api, suggest }
}

it("leaves the dose of an exercise that AI suggested to the doctor", async () => {
  const { api, suggest } = openSection()
  await userEvent.click(
    await screen.findByRole("button", { name: "Soạn lộ trình" })
  )
  const ask = await screen.findByRole("button", { name: "Nhờ AI gợi ý" })
  suggest()
  await userEvent.click(ask)

  expect(await screen.findByText(/bản nháp gồm 1 bài tập/)).toBeInTheDocument()
  expect(screen.getByText("Walking").closest("li")).toHaveTextContent(
    "không có trích dẫn khớp"
  )
  expect(api.count(ASK)).toBe(1)
  await userEvent.click(screen.getByRole("button", { name: "Sửa" }))
  expect(await screen.findByLabelText("Liều lượng")).toHaveValue("")
  expect(screen.getByText("AI gợi ý")).toBeInTheDocument()
  expect(screen.getByText("Fits this stage.")).toBeInTheDocument()
  expect(screen.queryByRole("button", { name: "Nhờ AI gợi ý" })).toBeNull()
})

it("keeps what the doctor typed when the AI draft arrives", async () => {
  const { suggest } = openSection()
  await userEvent.click(
    await screen.findByRole("button", { name: "Soạn lộ trình" })
  )
  await userEvent.click(
    await screen.findByRole("checkbox", { name: /left arm/ })
  )
  await userEvent.type(screen.getByLabelText("Liều lượng"), "2 kg")
  suggest()
  await userEvent.click(screen.getByRole("button", { name: "Nhờ AI gợi ý" }))

  expect(
    await screen.findByRole("button", { name: "Xem bản nháp của AI" })
  ).toBeInTheDocument()
  expect(screen.getByLabelText("Liều lượng")).toHaveValue("2 kg")
})

it("saves the draft under the name it was given", async () => {
  const api = openDraft([item("left_arm", "Lifting, left arm")])
  const name = await screen.findByRole("textbox", { name: "Tên phiên bản" })
  expect(name).toHaveValue("")
  await userEvent.type(name, "First week")
  await userEvent.click(screen.getByRole("button", { name: "Lưu bản nháp" }))

  await waitFor(() => expect(api.count(SAVE)).toBe(1))
  expect(api.requests.find(({ route }) => route === SAVE)?.body).toMatchObject({
    name: "First week",
  })
})
