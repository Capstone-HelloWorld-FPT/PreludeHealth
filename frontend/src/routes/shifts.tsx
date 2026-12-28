import { createFileRoute } from "@tanstack/react-router"

import { ShiftsPage } from "@/features/shifts"
import { site } from "@/lib/site"

export const Route = createFileRoute("/shifts")({
  head: () => ({
    meta: [
      { title: `Ca làm việc — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ShiftsPage,
})
