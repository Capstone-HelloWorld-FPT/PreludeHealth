import { createFileRoute } from "@tanstack/react-router"

import { PatientPage } from "@/features/examinations"
import { site } from "@/lib/site"

export const Route = createFileRoute("/patients_/$patientId")({
  // `examine` opens the form at once.
  validateSearch: (search): { examine?: true } =>
    search.examine === true ? { examine: true } : {},
  head: () => ({
    meta: [
      { title: `Người bệnh — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: function PatientRoute() {
    const { patientId } = Route.useParams()
    const { examine = false } = Route.useSearch()
    return (
      <PatientPage key={patientId} patientId={patientId} examines={examine} />
    )
  },
})
