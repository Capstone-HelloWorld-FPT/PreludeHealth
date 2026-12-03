import { createMiddleware, createStart } from "@tanstack/react-start"

const ACCESS_TOKEN_COOKIE = "prelude_access_token"
const REFRESH_TOKEN_COOKIE = "prelude_refresh_token"
const REFRESH_WINDOW_SECONDS = 60

function parseCookies(cookieHeader: string | null): Record<string, string> {
  if (!cookieHeader) return {}
  const cookies: Record<string, string> = {}
  for (const part of cookieHeader.split(";")) {
    const separatorIndex = part.indexOf("=")
    if (separatorIndex === -1) continue
    const name = part.slice(0, separatorIndex).trim()
    const value = part.slice(separatorIndex + 1).trim()
    if (name) cookies[name] = value
  }
  return cookies
}

function isJwtExpiredOrExpiring(token: string | undefined): boolean {
  if (!token) return true
  const parts = token.split(".")
  if (parts.length !== 3) return true
  try {
    const payload = JSON.parse(
      Buffer.from(parts[1], "base64url").toString("utf8")
    ) as { exp?: unknown }
    if (typeof payload.exp !== "number") return true
    const nowSeconds = Math.floor(Date.now() / 1000)
    return payload.exp <= nowSeconds + REFRESH_WINDOW_SECONDS
  } catch {
    return true
  }
}

function getBackendBaseUrl(): string {
  if (process.env.BACKEND_URL) return process.env.BACKEND_URL
  return process.env.NODE_ENV === "production"
    ? "http://prelude-backend:8000"
    : "http://localhost:8000"
}

const authRefreshMiddleware = createMiddleware({ type: "request" }).server(
  async ({ next, request }) => {
    const cookieHeader = request.headers.get("cookie")
    const cookies = parseCookies(cookieHeader)
    const refreshToken = cookies[REFRESH_TOKEN_COOKIE]
    const accessToken = cookies[ACCESS_TOKEN_COOKIE]

    let setCookies: Array<string> = []

    if (refreshToken && isJwtExpiredOrExpiring(accessToken)) {
      try {
        const refreshResponse = await fetch(
          `${getBackendBaseUrl()}/api/auth/refresh`,
          {
            method: "POST",
            headers: {
              Accept: "application/json",
              Cookie: `${REFRESH_TOKEN_COOKIE}=${refreshToken}`,
            },
          }
        )
        setCookies = refreshResponse.headers.getSetCookie()
      } catch {
        // Backend unreachable during SSR; let the page render and client retry.
      }
    }

    const result = await next()

    if (setCookies.length > 0) {
      for (const cookie of setCookies) {
        result.response.headers.append("set-cookie", cookie)
      }
    }

    return result
  }
)

export const startInstance = createStart(() => ({
  requestMiddleware: [authRefreshMiddleware],
}))
