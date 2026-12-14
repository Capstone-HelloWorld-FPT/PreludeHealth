import { createFileRoute } from "@tanstack/react-router"

import { LoginPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/login")({
  validateSearch: (
    search: Record<string, unknown>
  ): { error?: string; redirect?: string } => ({
    ...(typeof search.error === "string" ? { error: search.error } : {}),
    // Only Prelude Studio's sign-in comes back; anything else could lead off the site.
    ...(typeof search.redirect === "string" &&
    search.redirect.startsWith("/studio/authorize?")
      ? { redirect: search.redirect }
      : {}),
  }),
  head: () => ({
    meta: [{ title: `Sign in — ${site.name}` }],
  }),
  component: LoginRoute,
})

function LoginRoute() {
  const { error, redirect } = Route.useSearch()
  return <LoginPage oauthError={error} redirectTo={redirect} />
}
