import { createFileRoute, notFound } from "@tanstack/react-router"

import { GuidelinePage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/guidelines/$guidelineId")({
  params: {
    parse: ({ guidelineId }) => {
      const id = Number(guidelineId)
      if (!Number.isSafeInteger(id) || id < 1) throw notFound()
      return { guidelineId: id }
    },
    stringify: ({ guidelineId }) => ({ guidelineId: String(guidelineId) }),
  },
  head: () => ({
    meta: [{ title: `Hướng dẫn chuyên môn · Quản trị — ${site.name}` }],
  }),
  component: RouteComponent,
})

function RouteComponent() {
  const { guidelineId } = Route.useParams()
  return <GuidelinePage key={guidelineId} guidelineId={guidelineId} />
}
