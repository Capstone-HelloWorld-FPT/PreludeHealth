import { createFileRoute } from "@tanstack/react-router"

import { VerifyEmailPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/verify-email")({
  validateSearch: (search: Record<string, unknown>) => ({
    email: typeof search.email === "string" ? search.email : "",
  }),
  head: () => ({
    meta: [{ title: `Verify email — ${site.name}` }],
  }),
  component: VerifyEmailRoute,
})

function VerifyEmailRoute() {
  const { email } = Route.useSearch()
  return <VerifyEmailPage initialEmail={email} />
}
