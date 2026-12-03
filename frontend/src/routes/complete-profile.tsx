import { createFileRoute } from "@tanstack/react-router"

import { CompleteProfilePage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/complete-profile")({
  ssr: false,
  head: () => ({
    meta: [{ title: `Complete profile — ${site.name}` }],
  }),
  component: CompleteProfilePage,
})
