import { createFileRoute } from "@tanstack/react-router"

import { HomePage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/home")({
  head: () => ({
    meta: [{ title: `Home — ${site.name}` }],
  }),
  component: HomePage,
})
