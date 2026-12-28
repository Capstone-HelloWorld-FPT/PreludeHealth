import { createFileRoute } from "@tanstack/react-router"

import { LoginPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/login")({
  // Only Prelude Studio's sign-in comes back; anything else could lead off the site.
  validateSearch: (search: Record<string, unknown>): { redirect?: string } =>
    typeof search.redirect === "string" &&
    search.redirect.startsWith("/studio/authorize?")
      ? { redirect: search.redirect }
      : {},
  head: () => ({
    meta: [{ title: `Đăng nhập — ${site.name}` }],
  }),
  component: LoginRoute,
})

function LoginRoute() {
  return <LoginPage redirectTo={Route.useSearch().redirect} />
}
