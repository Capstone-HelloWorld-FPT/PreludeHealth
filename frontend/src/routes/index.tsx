import { createFileRoute } from "@tanstack/react-router"

import { LandingPage } from "@/features/landing"
import { site } from "@/lib/site"

// The page's description and share tags are in index.html.
export const Route = createFileRoute("/")({
  head: () => ({
    meta: [
      { title: `${site.name} | Rehabilitation answers and care pathways` },
    ],
  }),
  component: LandingPage,
})
