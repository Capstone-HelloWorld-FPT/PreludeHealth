import { vi } from "vitest"

type Reply = { status?: number; body?: unknown }

/**
 * Fakes the API at `fetch`, by "METHOD /path". Returns the requests made, so a
 * test can check them. A request nobody expected gets a 404.
 */
export function stubApi(replies: Record<string, Reply>) {
  const requests: Array<{ route: string; body: unknown }> = []

  vi.stubGlobal("fetch", async (input: string, init: RequestInit = {}) => {
    const route = `${init.method ?? "GET"} ${input}`
    if (route === "POST /api/auth/session/tokens") {
      return Response.json({ access_token: "test-token" })
    }
    requests.push({
      route,
      body: typeof init.body === "string" ? JSON.parse(init.body) : undefined,
    })
    const { status = 200, body = {} } = replies[route] ?? { status: 404 }
    return status === 204
      ? new Response(null, { status })
      : Response.json(body, { status })
  })

  return {
    requests,
    count: (route: string) =>
      requests.filter((request) => request.route === route).length,
  }
}
