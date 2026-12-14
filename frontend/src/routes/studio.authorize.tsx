import { createFileRoute } from "@tanstack/react-router"

import { StudioAuthorizePage, parseStudioRequest } from "@/features/studio"
import { site } from "@/lib/site"

export const Route = createFileRoute("/studio/authorize")({
  ssr: false,
  validateSearch: (search: Record<string, unknown>) => search,
  head: () => ({
    meta: [
      { title: `Prelude Studio — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: StudioAuthorizeRoute,
})

function StudioAuthorizeRoute() {
  return <StudioAuthorizePage request={parseStudioRequest(Route.useSearch())} />
}
