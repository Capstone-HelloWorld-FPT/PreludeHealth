import { createFileRoute } from "@tanstack/react-router"

import { SessionPage } from "@/features/training"
import { site } from "@/lib/site"

export const Route = createFileRoute("/sessions/$sessionId")({
  head: () => ({
    meta: [
      { title: `Therapy session — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: function SessionRoute() {
    const { sessionId } = Route.useParams()
    return <SessionPage key={sessionId} sessionId={sessionId} />
  },
})
