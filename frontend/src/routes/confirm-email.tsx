import { createFileRoute } from "@tanstack/react-router"

import { ConfirmEmailPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/confirm-email")({
  head: () => ({
    meta: [{ title: `Xác nhận email mới — ${site.name}` }],
  }),
  component: ConfirmEmailPage,
})
