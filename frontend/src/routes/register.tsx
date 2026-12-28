import { createFileRoute } from "@tanstack/react-router"

import { RegisterPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/register")({
  head: () => ({
    meta: [{ title: `Đăng ký — ${site.name}` }],
  }),
  component: RegisterPage,
})
