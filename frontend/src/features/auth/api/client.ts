import type { ProblemDetails, Session } from "../types"

export class ApiError extends Error {
  readonly status: number
  /** Messages for the fields of the request body, by field name. */
  readonly errors?: Record<string, Array<string>>

  constructor(status: number, problem: ProblemDetails) {
    super(
      problem.detail ?? problem.title ?? `Request failed with status ${status}`
    )
    this.name = "ApiError"
    this.status = status
    this.errors = fieldErrors(problem)
  }
}

function fieldErrors({ errors }: ProblemDetails) {
  const fields: Record<string, Array<string>> = {}
  for (const { location, message } of errors ?? []) {
    if (!message || !location?.startsWith("body.")) continue
    const field = location.slice("body.".length)
    fields[field] = [...(fields[field] ?? []), message]
  }
  return Object.keys(fields).length > 0 ? fields : undefined
}

// Kept in memory only, out of reach of anything that reads storage. After a
// reload, the HttpOnly refresh cookie gets a new one.
let accessToken: string | null = null
let refreshing: Promise<boolean> | null = null

export function setAccessToken(token: string | null) {
  accessToken = token
}

/** Swaps the refresh cookie for a new access token, one tab at a time: each cookie works once. */
function refreshSession(): Promise<boolean> {
  refreshing ??= navigator.locks
    .request("prelude-session", async () => {
      const response = await fetch("/api/auth/session/tokens", {
        method: "POST",
        headers: { Accept: "application/json" },
      })
      if (!response.ok) {
        setAccessToken(null)
        return false
      }
      const session = (await response.json()) as Session
      setAccessToken(session.access_token)
      return true
    })
    .catch(() => false)
    .finally(() => {
      refreshing = null
    })
  return refreshing
}

type ApiOptions = {
  /** False for endpoints that work without a session, such as signing in. */
  authenticated?: boolean
}

async function request(
  path: string,
  init: RequestInit,
  { authenticated = true }: ApiOptions
) {
  const send = () =>
    fetch(path, {
      ...init,
      headers: {
        Accept: "application/json",
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...(authenticated && accessToken
          ? { Authorization: `Bearer ${accessToken}` }
          : {}),
        ...init.headers,
      },
    })

  if (authenticated && !accessToken) await refreshSession()
  let response = await send()

  if (response.status === 401 && authenticated && accessToken) {
    if (await refreshSession()) response = await send()
  }

  if (!response.ok) {
    const problem = (await response.json().catch(() => ({}))) as ProblemDetails
    throw new ApiError(response.status, problem)
  }
  return response
}

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
  options: ApiOptions = {}
): Promise<T> {
  const response = await request(path, init, options)
  return response.status === 204
    ? (undefined as T)
    : ((await response.json()) as T)
}

export async function apiFetchImage(path: string): Promise<Blob> {
  const response = await request(path, { headers: { Accept: "image/*" } }, {})
  return response.blob()
}
