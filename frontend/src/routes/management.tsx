import { createFileRoute } from "@tanstack/react-router"

import { ManagementLayout } from "@/features/management"
import { site } from "@/lib/site"

// Everything under /management talks to the API from the browser with the user's session...
export const Route = createFileRoute("/management")({
  ssr: false,
  head: () => ({
    meta: [
      { title: `Management — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ManagementLayout,
})
