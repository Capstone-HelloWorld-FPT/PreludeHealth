import { createFileRoute } from "@tanstack/react-router"

import { ChatPage } from "@/features/chat"
import { site } from "@/lib/site"

export const Route = createFileRoute("/app")({
  ssr: false,
  head: () => ({
    meta: [
      { title: `Chat — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ChatPage,
})
