import { isAway, lock } from "../idle"
import type { ProblemDetails, Session } from "../types"

export class ApiError extends Error {
  readonly status: number
  /** Messages for the fields of the request body, by field name. */
  readonly errors?: Record<string, Array<string>>

  constructor(status: number, problem: ProblemDetails) {
    super(
      problem.detail ?? problem.title ?? `Yêu cầu thất bại (mã lỗi ${status})`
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

/** Runs what changes the session one at a time across tabs, so a slow renewal can't undo a sign-in. */
export function withSessionLock<T>(change: () => Promise<T>): Promise<T> {
  return navigator.locks.request("prelude-session", change)
}

/** Swaps the refresh cookie for a new access token, one tab at a time. */
function refreshSession(): Promise<boolean> {
  refreshing ??= withSessionLock(async () => {
    const response = await fetch("/api/auth/session/tokens", {
      method: "POST",
      headers: { Accept: "application/json" },
    })
    if (response.status === 401) {
      setAccessToken(null)
      return false
    }
    // The API is unwell, which doesn't mean the person is signed out.
    if (!response.ok) throw await apiError(response)
    const session = (await response.json()) as Session
    setAccessToken(session.access_token)
    return true
  }).finally(() => {
    refreshing = null
  })
  return refreshing
}

type ApiOptions = {
  /** False for endpoints that work without a session, such as signing in. */
  authenticated?: boolean
}

/** `fetch` with the user's session, which is refreshed once when it has expired. */
export async function authFetch(
  input: RequestInfo | URL,
  init: RequestInit = {},
  { authenticated = true }: ApiOptions = {}
): Promise<Response> {
  const send = async () => {
    const headers = new Headers(init.headers)
    if (isAway()) headers.set("X-Background", "true")
    if (authenticated && accessToken) {
      headers.set("Authorization", `Bearer ${accessToken}`)
    }
    const response = await fetch(input, { ...init, headers })
    if (response.status === 403) {
      const { code } = (await response
        .clone()
        .json()
        .catch(() => ({}))) as ProblemDetails
      if (code === "session_locked") lock()
    }
    return response
  }

  if (authenticated && !accessToken) await refreshSession()
  const response = await send()
  if (
    response.status === 401 &&
    authenticated &&
    accessToken &&
    (await refreshSession())
  ) {
    return send()
  }
  return response
}

export async function apiError(response: Response) {
  const problem = (await response.json().catch(() => ({}))) as ProblemDetails
  return new ApiError(response.status, problem)
}

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
  options: ApiOptions = {}
): Promise<T> {
  const headers = new Headers(init.headers)
  headers.set("Accept", "application/json")
  if (init.body) headers.set("Content-Type", "application/json")

  const response = await authFetch(path, { ...init, headers }, options)
  if (!response.ok) throw await apiError(response)
  return response.status === 204
    ? (undefined as T)
    : ((await response.json()) as T)
}

export async function apiFetchImage(path: string): Promise<Blob> {
  const response = await authFetch(path, { headers: { Accept: "image/*" } })
  if (!response.ok) throw await apiError(response)
  return response.blob()
}
