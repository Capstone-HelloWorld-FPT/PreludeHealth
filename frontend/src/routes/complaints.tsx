import { createFileRoute } from "@tanstack/react-router"

import { ComplaintsPage } from "@/features/complaints"
import { site } from "@/lib/site"

export const Route = createFileRoute("/complaints")({
  head: () => ({
    meta: [
      { title: `Khiếu nại — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ComplaintsPage,
})
