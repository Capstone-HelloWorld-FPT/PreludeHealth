import { createFileRoute } from "@tanstack/react-router"

import { CatalogPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/permissions")({
  head: () => ({
    meta: [{ title: `Permissions · Management — ${site.name}` }],
  }),
  component: CatalogPage,
})
