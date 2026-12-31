import { createFileRoute } from "@tanstack/react-router"

import { TermsPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/terms")({
  head: () => ({
    meta: [{ title: `Điều khoản sử dụng — ${site.name}` }],
  }),
  component: TermsPage,
})
