import { screen } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { managementKeys } from "../../api/management"
import { RolesPage } from "./roles-page"

const role = {
  id: 1,
  name: "doctor",
  label: "Doctor",
  description: null,
  weight: 10,
  is_default: false,
  parents: [],
  permissions: [],
  created_at: "2026-01-01T00:00:00Z",
}

it("keeps a role open while its permissions change", async () => {
  const replies = { "GET /api/roles": { body: { roles: [role] } } }
  stubApi(replies)
  const { queryClient } = renderWithClient(<RolesPage />)
  const user = userEvent.setup()
  await user.click(
    await screen.findByRole("button", { name: "Actions for Doctor" })
  )
  await user.click(
    await screen.findByRole("menuitem", { name: "Edit & permissions" })
  )
  expect(await screen.findByRole("dialog")).toHaveTextContent("Priority 10")

  replies["GET /api/roles"].body.roles = [{ ...role, weight: 20 }]
  await queryClient.invalidateQueries({ queryKey: managementKeys.all })
  expect(await screen.findByText(/Priority 20/)).toBeInTheDocument()
  expect(screen.getByRole("dialog")).toBeInTheDocument()
})
