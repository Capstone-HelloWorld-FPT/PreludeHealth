import { createFileRoute } from "@tanstack/react-router"

import { AskPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/ask")({
  head: () => ({
    meta: [{ title: `Ask · Management — ${site.name}` }],
  }),
  component: AskPage,
})
