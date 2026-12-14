import type { ApiErrorBody } from "../types"

export class ApiError extends Error {
  readonly status: number
  readonly code?: string
  readonly email?: string
  readonly errors?: Record<string, Array<string>>

  constructor(status: number, body: ApiErrorBody) {
    super(body.message ?? `Request failed with status ${status}`)
    this.name = "ApiError"
    this.status = status
    this.code = body.code
    this.email = body.email
    this.errors = body.errors
  }
}

let refreshInFlight: Promise<boolean> | null = null

async function refreshSession(): Promise<boolean> {
  if (!refreshInFlight) {
    refreshInFlight = fetch("/api/auth/refresh", {
      method: "POST",
      credentials: "include",
      headers: { Accept: "application/json" },
    })
      .then((res) => res.ok)
      .catch(() => false)
      .finally(() => {
        refreshInFlight = null
      })
  }
  return refreshInFlight
}

/** `fetch` with the user's session, which is refreshed once when it has expired. */
export async function authFetch(
  input: RequestInfo | URL,
  init: RequestInit = {},
  options: { retryOnUnauthorized?: boolean } = {}
): Promise<Response> {
  const { retryOnUnauthorized = true } = options
  const makeRequest = () => fetch(input, { ...init, credentials: "include" })

  const response = await makeRequest()
  if (
    response.status === 401 &&
    retryOnUnauthorized &&
    (await refreshSession())
  ) {
    return makeRequest()
  }
  return response
}

export async function apiError(response: Response) {
  const body = (await response.json().catch(() => ({}))) as ApiErrorBody
  return new ApiError(response.status, body)
}

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
  options: { retryOnUnauthorized?: boolean } = {}
): Promise<T> {
  const response = await authFetch(
    path,
    {
      ...init,
      headers: {
        Accept: "application/json",
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...init.headers,
      },
    },
    options
  )

  if (!response.ok) {
    throw await apiError(response)
  }
  if (response.status === 204) {
    return undefined as T
  }
  return (await response.json().catch(() => ({}))) as T
}
