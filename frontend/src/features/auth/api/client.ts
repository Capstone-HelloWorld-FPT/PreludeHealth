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

export async function apiFetch<T>(
  path: string,
  init: RequestInit = {},
  options: { retryOnUnauthorized?: boolean } = {}
): Promise<T> {
  const { retryOnUnauthorized = true } = options

  const makeRequest = () =>
    fetch(path, {
      ...init,
      credentials: "include",
      headers: {
        Accept: "application/json",
        ...(init.body ? { "Content-Type": "application/json" } : {}),
        ...init.headers,
      },
    })

  let response = await makeRequest()

  if (response.status === 401 && retryOnUnauthorized) {
    const refreshed = await refreshSession()
    if (refreshed) {
      response = await makeRequest()
    }
  }

  if (response.status === 204) {
    return undefined as T
  }

  const data = (await response.json().catch(() => ({}))) as T & ApiErrorBody

  if (!response.ok) {
    throw new ApiError(response.status, data)
  }

  return data
}
