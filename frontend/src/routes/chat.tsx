import { createFileRoute } from "@tanstack/react-router"

import { ChatPage } from "@/features/chat"
import { site } from "@/lib/site"

export const Route = createFileRoute("/chat")({
  head: () => ({
    meta: [
      { title: `Trò chuyện — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ChatPage,
})
