import { createFileRoute } from "@tanstack/react-router"

import { VerifyEmailPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/verify-email")({
  head: () => ({
    meta: [{ title: `Verify email — ${site.name}` }],
  }),
  component: VerifyEmailPage,
})
