import { createFileRoute } from "@tanstack/react-router"

import { AuditPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/audit-logs")({
  head: () => ({
    meta: [{ title: `Audit log · Management — ${site.name}` }],
  }),
  component: AuditPage,
})
