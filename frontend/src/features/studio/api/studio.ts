import { z } from "zod"

import { apiFetch } from "@/features/auth"

import type { StudioAuthorizationRequest } from "../types"

const requestSchema = z.object({
  port: z.coerce.number().int().min(1024).max(65535),
  state: z.coerce.string().regex(/^[\w-]{43}$/),
  code_challenge: z.coerce.string().regex(/^[\w-]{43}$/),
})

/** `null` when the link is malformed: opened by hand, or cut short. */
export function parseStudioRequest(
  search: Record<string, unknown>
): StudioAuthorizationRequest | null {
  return requestSchema.safeParse(search).data ?? null
}

/** This page's own address, for sign-in to come back to. */
export function studioAuthorizePath(request: StudioAuthorizationRequest) {
  const query = new URLSearchParams({
    port: String(request.port),
    state: request.state,
    code_challenge: request.code_challenge,
  })
  return `/studio/authorize?${query}`
}

/** Approves the Studio, and returns where to hand it the code: always this computer. */
export async function authorizeStudio(request: StudioAuthorizationRequest) {
  const { code } = await apiFetch<{ code: string }>(
    "/api/auth/studio/authorizations",
    {
      method: "POST",
      body: JSON.stringify({ code_challenge: request.code_challenge }),
    }
  )
  const query = new URLSearchParams({ code, state: request.state })
  return `http://127.0.0.1:${request.port}/callback?${query}`
}
