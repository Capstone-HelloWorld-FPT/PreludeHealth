import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ClinicPage } from "./clinic-page"

const setting = (key: string, change: object) => ({
  key,
  label: key,
  kind: "clinical",
  value: null,
  suggested: null,
  effect: "must_set",
  choices: [],
  is_switch: false,
  ...change,
})

function open() {
  const api = stubApi({
    "GET /api/auth/me": {
      body: {
        account: {
          id: 7,
          first_name: "Test",
          full_name: "Test User",
          email: "user@example.test",
          email_verified_at: "2026-01-01T00:00:00Z",
        },
      },
    },
    "GET /api/me/roles": {
      body: {
        permissions: [
          {
            node: "clinic.clinical_settings.manage",
            allowed: true,
            source: { type: "role" },
          },
        ],
      },
    },
    "GET /api/me/notifications": {
      body: { notifications: [], unread_count: 0, next_cursor: null },
    },
    "GET /api/exercises": {
      body: {
        exercises: [
          {
            id: "x",
            code: "34",
            name: "Sitting up",
            reference: "Procedure 34",
            usual_time: "10 minutes",
            is_active: false,
            locks: ["A fracture"],
            too_early: [],
            cautions: [],
            reviewed_by: null,
            reviewed_at: null,
          },
        ],
      },
    },
    "GET /api/settings": {
      body: {
        settings: [
          setting("pressure", {}),
          setting("home", {
            suggested: false,
            effect: "default",
            is_switch: true,
          }),
          setting("lock", { kind: "technical", value: 5 }),
        ],
      },
    },
    "PUT /api/exercises/x/review": {},
    "PUT /api/settings/pressure": {},
    "PUT /api/settings/home": {},
  })
  const router = createRouter({
    routeTree: createRootRoute({ component: ClinicPage }),
    history: createMemoryHistory(),
  })
  renderWithClient(<RouterProvider router={router} />)
  return api
}

it("approves an exercise after showing its rules", async () => {
  const api = open()
  await userEvent.click(await screen.findByText("Sitting up"))
  expect(screen.getByText("A fracture")).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Approve" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/exercises/x/review",
      body: { approved: true },
    })
  )
})

it("saves a number, and wants a reason once a value applies", async () => {
  const api = open()
  await userEvent.click(
    await screen.findByRole("button", { name: /pressure.*Not set/ })
  )
  expect(screen.queryByLabelText("Why it changes")).not.toBeInTheDocument()
  await userEvent.type(screen.getByLabelText("Value"), "160")
  await userEvent.click(screen.getByRole("button", { name: "Save" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/settings/pressure",
      body: { value: 160 },
    })
  )

  await userEvent.click(await screen.findByRole("button", { name: /home.*No/ }))
  await userEvent.selectOptions(screen.getByLabelText("Value"), "Yes")
  await userEvent.type(screen.getByLabelText("Why it changes"), "Safe")
  await userEvent.click(screen.getByRole("button", { name: "Save" }))
  await waitFor(() =>
    expect(api.requests).toContainEqual({
      route: "PUT /api/settings/home",
      body: { value: true, reason: "Safe" },
    })
  )
  expect(screen.queryByText("lock")).not.toBeInTheDocument()
})
