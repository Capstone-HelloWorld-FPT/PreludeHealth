import { createFileRoute } from "@tanstack/react-router"

import { LoginPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/login")({
  head: () => ({
    meta: [{ title: `Sign in — ${site.name}` }],
  }),
  component: LoginPage,
})
