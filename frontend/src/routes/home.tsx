import { createFileRoute } from "@tanstack/react-router"

import { HomePage } from "@/features/home"
import { site } from "@/lib/site"

export const Route = createFileRoute("/home")({
  head: () => ({
    meta: [
      { title: `Trang chủ — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: HomePage,
})
