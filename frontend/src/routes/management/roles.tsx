import { createFileRoute } from "@tanstack/react-router"

import { RolesPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/roles")({
  head: () => ({
    meta: [{ title: `Roles · Management — ${site.name}` }],
  }),
  component: RolesPage,
})
