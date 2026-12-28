import { createFileRoute } from "@tanstack/react-router"

import { ClinicPage } from "@/features/clinic"
import { site } from "@/lib/site"

export const Route = createFileRoute("/clinic")({
  head: () => ({
    meta: [
      { title: `Clinic — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ClinicPage,
})
