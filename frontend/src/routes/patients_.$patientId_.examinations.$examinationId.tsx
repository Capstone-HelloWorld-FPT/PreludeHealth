import { createFileRoute } from "@tanstack/react-router"

import { ExaminationPage } from "@/features/examinations"
import { site } from "@/lib/site"

export const Route = createFileRoute(
  "/patients_/$patientId_/examinations/$examinationId"
)({
  head: () => ({
    meta: [
      { title: `Chi tiết lần khám — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: function ExaminationRoute() {
    const { patientId, examinationId } = Route.useParams()
    return (
      <ExaminationPage
        key={examinationId}
        patientId={patientId}
        examinationId={examinationId}
      />
    )
  },
})
