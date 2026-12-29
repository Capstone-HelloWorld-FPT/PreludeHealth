import { createFileRoute } from "@tanstack/react-router"

import { DataRequestsPage } from "@/features/data-requests"
import { site } from "@/lib/site"

export const Route = createFileRoute("/data-requests")({
  head: () => ({
    meta: [
      { title: `Yêu cầu về dữ liệu — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: DataRequestsPage,
})
