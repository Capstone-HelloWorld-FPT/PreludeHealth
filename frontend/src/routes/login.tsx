import { createFileRoute } from "@tanstack/react-router"

import { LoginPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/login")({
  validateSearch: (search: Record<string, unknown>): { error?: string } =>
    typeof search.error === "string" ? { error: search.error } : {},
  head: () => ({
    meta: [{ title: `Sign in — ${site.name}` }],
  }),
  component: LoginRoute,
})

function LoginRoute() {
  const { error } = Route.useSearch()
  return <LoginPage oauthError={error} />
}
