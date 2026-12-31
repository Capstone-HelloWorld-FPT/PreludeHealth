import { createFileRoute } from "@tanstack/react-router"

import { ForgotPasswordPage } from "@/features/auth"
import { site } from "@/lib/site"

export const Route = createFileRoute("/forgot-password")({
  head: () => ({
    meta: [{ title: `Quên mật khẩu — ${site.name}` }],
  }),
  component: ForgotPasswordPage,
})
