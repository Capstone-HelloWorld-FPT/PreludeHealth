import { createFileRoute } from "@tanstack/react-router"

import { ActivatePage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/activate")({
  head: () => ({
    meta: [{ title: `Kích hoạt tài khoản — ${site.name}` }],
  }),
  component: ActivatePage,
})
