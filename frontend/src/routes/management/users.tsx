import { createFileRoute } from "@tanstack/react-router"

import { UsersPage } from "@/features/management"
import { site } from "@/lib/site"

export const Route = createFileRoute("/management/users")({
  head: () => ({
    meta: [{ title: `Người dùng · Quản trị — ${site.name}` }],
  }),
  component: UsersPage,
})
