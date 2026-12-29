import { createFileRoute } from "@tanstack/react-router"

import { AssessmentPage } from "@/features/training"
import { site } from "@/lib/site"

export const Route = createFileRoute("/assessments/$orderId")({
  head: () => ({
    meta: [
      { title: `Lượng giá — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: function AssessmentRoute() {
    const { orderId } = Route.useParams()
    return <AssessmentPage key={orderId} orderId={orderId} />
  },
})
