import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ViolationsSheet } from "./violations-sheet"
import type { ManagedUser } from "../../types"

const user: ManagedUser = {
  id: 7,
  first_name: "Test",
  last_name: "User",
  full_name: "Test User",
  email: "user@example.test",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  is_super_admin: false,
  is_work_locked: false,
  is_awaiting_activation: false,
  roles: [],
}
const PATH = "/api/accounts/7/violations"
const lock = {
  id: "v1",
  category: "terms",
  outcome: "locked",
  reason: "Reason",
  evidence: "Evidence",
  created_at: "2026-01-01T00:00:00Z",
  is_emailed: false,
  unlock_ground: null,
  unlock_note: null,
  unlocked_at: null,
}

const open = () =>
  renderWithClient(<ViolationsSheet user={user} open onOpenChange={() => {}} />)

it("says before recording whether the account will be locked", async () => {
  const api = stubApi({
    [`GET ${PATH}`]: { body: { violations: [] } },
    [`POST ${PATH}`]: { status: 201, body: { violation: lock } },
  })
  open()
  expect(
    await screen.findByRole("button", { name: "Ghi nhận và nhắc" })
  ).toBeVisible()
  await userEvent.selectOptions(
    screen.getByLabelText("Loại vi phạm"),
    "others_account"
  )
  await userEvent.type(screen.getByLabelText("Lý do"), "Reason")
  await userEvent.type(screen.getByLabelText("Bằng chứng"), "Evidence")
  await userEvent.click(
    screen.getByRole("button", { name: "Ghi nhận và khóa tài khoản" })
  )
  await waitFor(() =>
    expect(
      api.requests.find(({ route }) => route === `POST ${PATH}`)?.body
    ).toMatchObject({
      category: "others_account",
      reason: "Reason",
      evidence: "Evidence",
    })
  )
})

it("unlocks with a ground, and asks for a letter when no email was sent", async () => {
  const UNLOCK = `PUT ${PATH}/v1/unlock`
  const api = stubApi({
    [`GET ${PATH}`]: { body: { violations: [lock] } },
    [UNLOCK]: { body: { violation: lock } },
  })
  open()
  expect(await screen.findByText("Chưa báo được qua email")).toBeVisible()
  await userEvent.selectOptions(
    screen.getByLabelText("Căn cứ mở lại"),
    "promised"
  )
  await userEvent.type(screen.getByLabelText("Ghi chú"), "Note")
  await userEvent.click(
    screen.getByRole("button", { name: "Mở lại tài khoản" })
  )
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: UNLOCK,
      body: { ground: "promised", note: "Note" },
    })
  )
})
