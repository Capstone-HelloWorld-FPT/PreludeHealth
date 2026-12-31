import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import type { Patient } from "@/features/patients"

import { RoadmapSection } from "./roadmap-section"

vi.mock("@tanstack/react-router", () => ({ useNavigate: () => vi.fn() }))

const version = (status: string, change: object = {}) => ({
  id: "v1",
  version_no: 1,
  status,
  items: [],
  created_at: "2026-12-29T08:00:00Z",
  needs_review_at: null,
  paused_at: null,
  pause_reason: null,
  ...change,
})

function open(
  replies: Parameters<typeof stubApi>[0],
  patient: object = {},
  nodes = ["patients.roadmaps.approve"]
) {
  const api = stubApi(replies)
  renderWithClient(
    <RoadmapSection
      patient={{ id: "p", full_name: "An Võ", ...patient } as Patient}
      episodeId="e"
      doctorId={1}
      accountId={1}
      nodes={nodes}
    />
  )
  return api
}

const nothingApproved = {
  "GET /api/episodes/e/roadmap": {
    body: { roadmap: null, is_treatment_agreed: false },
  },
}

it("keeps the approval open with its reason when the draft is outdated", async () => {
  const versions = { body: { versions: [version("draft")] } }
  open({
    ...nothingApproved,
    "GET /api/episodes/e/roadmap-versions": versions,
    "GET /api/roadmap-versions/v1": {
      body: {
        version: version("draft"),
        changes_from_current: { added: [], removed: [], changed: [] },
      },
    },
    "PUT /api/roadmap-versions/v1/decision": {
      status: 409,
      body: { detail: "Hãy tạo bản nháp mới." },
    },
  })
  await userEvent.click(await screen.findByRole("button", { name: "Duyệt" }))
  versions.body.versions = [version("outdated")]
  const approve = await screen.findByRole("button", { name: "Duyệt" })
  await vi.waitFor(() => expect(approve).toBeEnabled())
  await userEvent.click(approve)

  expect(await screen.findByText(/đã hết hiệu lực/)).toBeInTheDocument()
  expect(screen.getByRole("dialog")).toHaveTextContent("Hãy tạo bản nháp mới.")
})

it.each([
  [true, "Bản nháp phiên bản 1 đã hết hiệu lực vì có lần khám mới."],
  [false, "Bản nháp phiên bản 1 đã hết hiệu lực. Hãy soạn bản nháp mới."],
])(
  "says why a draft is gone, after a new examination: %s",
  async (hasNewerExamination, sentence) => {
    open({
      ...nothingApproved,
      "GET /api/episodes/e/roadmap-versions": {
        body: {
          versions: [
            version("outdated", {
              has_newer_examination: hasNewerExamination,
            }),
          ],
        },
      },
    })
    expect(
      await screen.findByText(sentence, { exact: false })
    ).toBeInTheDocument()
  }
)

it.each([
  [undefined, "nên Trưởng khoa sẽ là người quyết định."],
  [
    {
      decision: "refused",
      decided_at: "2026-12-30T03:00:00Z",
      reason: "Chưa ổn",
    },
    "Trưởng khoa đã từ chối điều trị lúc",
  ],
])("says whether the head still has to decide", async (refusal, sentence) => {
  open(
    {
      "GET /api/episodes/e/roadmap": {
        body: {
          roadmap: version("approved"),
          is_treatment_agreed: false,
          clinic_refusal: refusal,
        },
      },
    },
    { decision_maker: { kind: "clinic" } },
    []
  )
  expect(
    await screen.findByText(sentence, { exact: false })
  ).toBeInTheDocument()
})

it.each([
  ["First week", 1],
  [undefined, 0],
])("names the roadmap in use when it has a name: %s", async (name, lines) => {
  open({
    "GET /api/episodes/e/roadmap": {
      body: {
        roadmap: version("approved", { name }),
        is_treatment_agreed: true,
      },
    },
    "GET /api/episodes/e/roadmap-versions": { body: { versions: [] } },
  })
  await screen.findByRole("heading", { name: "Lộ trình, phiên bản 1" })
  expect(screen.queryAllByText(/^Tên phiên bản:/)).toHaveLength(lines)
})

it("signs a consent with the code emailed for that decision", async () => {
  const sending = "POST /api/roadmap-versions/v1/signing-codes"
  const recording = "POST /api/roadmap-versions/v1/treatment-consents"
  const api = open({
    "GET /api/episodes/e/roadmap": {
      body: { roadmap: version("approved"), is_treatment_agreed: false },
    },
    "GET /api/episodes/e/roadmap-versions": { body: { versions: [] } },
    [sending]: { status: 204 },
    [recording]: { status: 201 },
  })
  await userEvent.click(
    await screen.findByRole("button", { name: "Ghi nhận đồng ý" })
  )
  await userEvent.click(screen.getByRole("radio", { name: "Mã qua email" }))
  await userEvent.type(screen.getByLabelText("Mã ký"), "123456")
  // A code for agreeing can't sign a refusal.
  await userEvent.click(screen.getByRole("radio", { name: "Từ chối" }))
  expect(screen.getByLabelText("Mã ký")).toHaveValue("")

  await userEvent.click(screen.getByRole("button", { name: "Gửi mã" }))
  await userEvent.type(screen.getByLabelText("Mã ký"), "654321")
  await userEvent.click(screen.getByRole("button", { name: "Lưu" }))
  await vi.waitFor(() => expect(api.count(recording)).toBe(1))
  const bodyOf = (route: string) =>
    api.requests.find((request) => request.route === route)?.body
  expect(bodyOf(sending)).toEqual({ decision: "refused" })
  expect(bodyOf(recording)).toMatchObject({
    decision: "refused",
    method: "otp",
    otp: "654321",
  })
})
