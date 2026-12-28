import { createFileRoute } from "@tanstack/react-router"

import { ClinicPage } from "@/features/clinic"
import { site } from "@/lib/site"

export const Route = createFileRoute("/clinic")({
  head: () => ({
    meta: [
      { title: `Phòng khám — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: ClinicPage,
})
