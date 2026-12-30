import {
  RouterProvider,
  createMemoryHistory,
  createRootRoute,
  createRouter,
} from "@tanstack/react-router"
import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { ClinicConsentForm } from "./clinic-consent-form"

const DECIDE = "PUT /api/roadmap-versions/version/clinic-consent"

const exercise = {
  id: "item",
  name: "Tập ngồi",
  dose: "3 x 10",
  frequency: null,
  stop_signs: null,
  safety_note: null,
  group: "suitable",
  is_home: false,
  citations: [],
}

it("sends no decision of the clinic without a reason", async () => {
  const api = stubApi({
    "GET /api/roadmap-versions/version": {
      body: { version: { items: [exercise] } },
    },
    [DECIDE]: { body: {} },
  })
  const done = vi.fn()
  const form = () => (
    <ClinicConsentForm
      consent={{
        roadmap_version_id: "version",
        version_no: 1,
        patient: { id: "p", full_name: "Lê Bình", date_of_birth: null },
      }}
      onDone={done}
    />
  )
  const router = createRouter({
    routeTree: createRootRoute({ component: form }),
    history: createMemoryHistory({ initialEntries: ["/"] }),
  })
  renderWithClient(<RouterProvider router={router} />)
  const user = userEvent.setup()

  await screen.findByText("Tập ngồi")
  const agree = screen.getByRole("button", { name: "Đồng ý" })
  const refuse = screen.getByRole("button", { name: "Từ chối" })
  expect(agree).toBeDisabled()
  expect(refuse).toBeDisabled()

  await user.type(screen.getByLabelText("Lý do"), "Cần tập sớm")
  await user.click(agree)

  await waitFor(() => expect(done).toHaveBeenCalled())
  expect(
    api.requests.find((request) => request.route === DECIDE)?.body
  ).toEqual({
    decision: "agreed",
    reason: "Cần tập sớm",
  })
})
