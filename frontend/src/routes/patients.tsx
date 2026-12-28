import { createFileRoute } from "@tanstack/react-router"

import { PatientsPage } from "@/features/patients"
import { site } from "@/lib/site"

export const Route = createFileRoute("/patients")({
  head: () => ({
    meta: [
      { title: `Patients — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: PatientsPage,
})
