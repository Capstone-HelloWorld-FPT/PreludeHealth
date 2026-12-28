import { createFileRoute } from "@tanstack/react-router"

import { DocumentsPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/documents/")({
  // The PDF whose sheet is open, so that a review can lead back to it...
  validateSearch: (search: Record<string, unknown>): { document?: number } => {
    const id = Number(search.document)
    return Number.isSafeInteger(id) && id > 0 ? { document: id } : {}
  },
  head: () => ({
    meta: [{ title: `Documents · Management — ${site.name}` }],
  }),
  component: RouteComponent,
})

function RouteComponent() {
  const { document } = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <DocumentsPage
      openId={document}
      onOpenChange={(id) =>
        void navigate({ search: { document: id }, replace: true })
      }
    />
  )
}
