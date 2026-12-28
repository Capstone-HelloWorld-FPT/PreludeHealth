import { createFileRoute, notFound } from "@tanstack/react-router"

import { DocumentReviewPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute(
  "/management/documents/$documentId/review"
)({
  params: {
    parse: ({ documentId }) => {
      const id = Number(documentId)
      if (!Number.isSafeInteger(id) || id < 1) throw notFound()
      return { documentId: id }
    },
    stringify: ({ documentId }) => ({ documentId: String(documentId) }),
  },
  // In the address, so that reloading stays on the page...
  validateSearch: (search: Record<string, unknown>) => {
    const page = Number(search.page)
    return { page: Number.isSafeInteger(page) && page > 0 ? page : 1 }
  },
  head: () => ({
    meta: [{ title: `Review · Management — ${site.name}` }],
  }),
  component: RouteComponent,
})

function RouteComponent() {
  const { documentId } = Route.useParams()
  const { page } = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <DocumentReviewPage
      key={documentId}
      documentId={documentId}
      page={page}
      onPageChange={(next) =>
        void navigate({ search: { page: next }, replace: true })
      }
    />
  )
}
