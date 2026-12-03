import { createFileRoute } from "@tanstack/react-router"

import { OverviewPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/")({
  head: () => ({
    meta: [{ title: `Overview · Management — ${site.name}` }],
  }),
  component: OverviewPage,
})
