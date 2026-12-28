import { DefaultChatTransport } from "ai"

import { apiError, authFetch } from "@/features/auth"

import type { ChatMessage } from "../types"

/** The oldest messages of a long chat are left out. */
const MESSAGES_SENT = 30

/** Streams replies from the backend, which keeps nothing: each request carries the chat's text. */
export const chatTransport = new DefaultChatTransport<ChatMessage>({
  api: "/api/chat-messages",
  fetch: async (input, init) => {
    const response = await authFetch(input, init)
    if (!response.ok) throw await apiError(response)
    return response
  },
  prepareSendMessagesRequest: ({ messages }) => ({
    body: {
      messages: messages.slice(-MESSAGES_SENT).map(({ role, parts }) => ({
        role,
        parts: parts.filter((part) => part.type === "text"),
      })),
    },
  }),
})
