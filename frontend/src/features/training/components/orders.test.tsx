import { screen } from "@testing-library/react"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { Orders } from "./orders"

const order = {
  id: "o",
  episode_id: "e",
  patient: { id: "p", full_name: "Some Patient", date_of_birth: null },
  kind: "therapy",
  skill: "physical",
  session_count: null,
  preferred_therapist: null,
  status: "cancelled",
  therapist: null,
  created_at: "2026-01-01T01:00:00Z",
  assigned_at: null,
  ended_at: "2026-01-02T02:30:00Z",
}

it("says when each order was made and when it was cancelled", async () => {
  stubApi({
    "GET /api/therapy-orders?episode_id=e&limit=100": {
      body: { orders: [order] },
    },
  })

  renderWithClient(<Orders episodeId="e" mayScore={false} />)

  expect(
    await screen.findByText(
      /^Chỉ định lúc .*01\/01\/2026 · Hủy lúc .*02\/01\/2026$/
    )
  ).toBeInTheDocument()
})
