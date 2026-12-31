import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { UserAccessSheet } from "./user-access-sheet"
import type { ManagedUser, Role, UserAccess } from "../../types"

const CREATED_AT = "2026-01-01T00:00:00Z"
const ACCESS = "GET /api/accounts/7/permissions"
const ASSIGN = "POST /api/accounts/7/roles"

const user: ManagedUser = {
  id: 7,
  first_name: "Test",
  last_name: "User",
  full_name: "Test User",
  email: "user@example.test",
  status: "active",
  created_at: CREATED_AT,
  is_super_admin: false,
  is_work_locked: false,
  is_awaiting_activation: false,
  roles: [],
}

const role: Role = {
  id: 3,
  name: "reviewer",
  label: "Reviewer",
  weight: 1,
  is_default: false,
  created_at: CREATED_AT,
  parents: [],
  permissions: [],
}

const access: UserAccess = {
  account: user,
  roles: [],
  direct_permissions: [],
  decisions: [],
}

const replies = {
  [ACCESS]: { body: access },
  "GET /api/roles": { body: { roles: [role] } },
  "GET /api/permissions/catalog": {
    body: { super_wildcard: "*", modules: [] },
  },
}

const sheet = (open: boolean) => (
  <UserAccessSheet user={user} open={open} onOpenChange={vi.fn()} />
)

it("loads a user's access only once the sheet opens", async () => {
  const api = stubApi(replies)
  const { unmount } = renderWithClient(sheet(false))
  expect(api.requests).toEqual([])
  unmount()

  renderWithClient(sheet(true))
  expect(await screen.findByText("Chưa có vai trò nào.")).toBeInTheDocument()
  expect(api.count(ACCESS)).toBe(1)
})

it("explains when the account may not view permissions", async () => {
  stubApi({ ...replies, [ACCESS]: { status: 403 } })
  renderWithClient(sheet(true))

  expect(
    await screen.findByText(/không có quyền xem quyền của người dùng này/)
  ).toBeInTheDocument()
})

it("asks for a role before calling the API", async () => {
  const api = stubApi(replies)
  renderWithClient(sheet(true))
  await screen.findByRole("option", { name: "Reviewer" })

  await userEvent.click(screen.getByRole("button", { name: "Gán vai trò" }))

  expect(await screen.findByText("Chọn một vai trò.")).toBeInTheDocument()
  expect(api.count(ASSIGN)).toBe(0)
})

it("assigns a role, then reloads the user's access", async () => {
  const api = stubApi({ ...replies, [ASSIGN]: { status: 201 } })
  renderWithClient(sheet(true))
  await screen.findByRole("option", { name: "Reviewer" })

  await userEvent.selectOptions(screen.getByLabelText("Vai trò"), "Reviewer")
  await userEvent.click(screen.getByRole("button", { name: "Gán vai trò" }))

  await waitFor(() => expect(api.count(ACCESS)).toBe(2))
  expect(api.requests).toContainEqual({ route: ASSIGN, body: { role_id: 3 } })
})

it("shows the API's message beside the field it is about", async () => {
  stubApi({
    ...replies,
    [ASSIGN]: {
      status: 422,
      body: {
        errors: [{ location: "body.role_id", message: "Role was deleted." }],
      },
    },
  })
  renderWithClient(sheet(true))
  await screen.findByRole("option", { name: "Reviewer" })

  await userEvent.selectOptions(screen.getByLabelText("Vai trò"), "Reviewer")
  await userEvent.click(screen.getByRole("button", { name: "Gán vai trò" }))

  expect(await screen.findByText("Role was deleted.")).toBeInTheDocument()
})
