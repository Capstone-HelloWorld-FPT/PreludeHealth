import { queryOptions } from "@tanstack/react-query"
import { DefaultChatTransport } from "ai"

import { apiError, apiFetch, authFetch } from "@/features/auth"
import type { Symptom } from "@/features/home"

import type { Availability, ChatMessage, EmergencySignOutcome } from "../types"

/** The oldest messages of a long chat are left out. */
const MESSAGES_SENT = 30

export const availabilityQuery = queryOptions({
  queryKey: ["chat", "availability"],
  queryFn: () => apiFetch<Availability>("/api/chat/availability"),
})

export function reportEmergencySign(sign: {
  client_key: string
  symptoms: Array<Symptom>
  patient_id?: string
}) {
  return apiFetch<EmergencySignOutcome>("/api/chat/emergency-signs", {
    method: "POST",
    body: JSON.stringify(sign),
  })
}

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
