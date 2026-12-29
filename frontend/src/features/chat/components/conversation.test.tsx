import { StrictMode } from "react"
import { waitFor } from "@testing-library/react"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { askWhenOpened } from "../first-question"
import { Conversation } from "./conversation"

it("sends the question asked on another page, once", async () => {
  const api = stubApi({ "POST /api/chat-messages": { status: 500 } })
  askWhenOpened("A question")

  const chat = (
    <StrictMode>
      <Conversation />
    </StrictMode>
  )
  const { unmount } = renderWithClient(chat)
  await waitFor(() => expect(api.count("POST /api/chat-messages")).toBe(1))
  const sent = api.requests.find(
    (request) => request.route === "POST /api/chat-messages"
  )
  expect(sent?.body).toEqual({
    messages: [{ role: "user", parts: [{ type: "text", text: "A question" }] }],
  })

  unmount()
  renderWithClient(chat)
  await new Promise((resolve) => setTimeout(resolve, 20))
  expect(api.count("POST /api/chat-messages")).toBe(1)
})
