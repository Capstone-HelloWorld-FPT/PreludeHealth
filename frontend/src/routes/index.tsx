import { createFileRoute } from "@tanstack/react-router"

import { LandingPage } from "@/features/landing"
import { site } from "@/lib/site"

// The page's description and share tags are in index.html.
export const Route = createFileRoute("/")({
  head: () => ({
    meta: [{ title: `${site.name} | Giải đáp và lộ trình phục hồi chức năng` }],
  }),
  component: LandingPage,
})
