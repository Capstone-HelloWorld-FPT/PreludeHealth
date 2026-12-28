import { createFileRoute } from "@tanstack/react-router"

import { GuidelinesPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/guidelines/")({
  head: () => ({
    meta: [{ title: `Hướng dẫn chuyên môn · Quản trị — ${site.name}` }],
  }),
  component: GuidelinesPage,
})
