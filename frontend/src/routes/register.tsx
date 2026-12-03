import { createFileRoute } from "@tanstack/react-router"

import { RegisterPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/register")({
  head: () => ({
    meta: [{ title: `Create account — ${site.name}` }],
  }),
  component: RegisterPage,
})
