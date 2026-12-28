import { StrictMode } from "react"
import { render, waitFor } from "@testing-library/react"
import { expect, it } from "vitest"

import { stubApi } from "@/test/api"

import { askWhenOpened } from "../first-question"
import { Conversation } from "./conversation"

it("sends the question asked on another page, once", async () => {
  const api = stubApi({ "POST /api/chat-messages": { status: 500 } })
  askWhenOpened("A question")

  const { unmount } = render(<Conversation />, { wrapper: StrictMode })
  await waitFor(() => expect(api.count("POST /api/chat-messages")).toBe(1))
  expect(api.requests[0].body).toEqual({
    messages: [{ role: "user", parts: [{ type: "text", text: "A question" }] }],
  })

  unmount()
  render(<Conversation />, { wrapper: StrictMode })
  await new Promise((resolve) => setTimeout(resolve, 20))
  expect(api.count("POST /api/chat-messages")).toBe(1)
})
