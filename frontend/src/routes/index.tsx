import { createFileRoute } from "@tanstack/react-router"

import { LandingPage, landingHead } from "@/features/landing"

export const Route = createFileRoute("/")({
  head: landingHead,
  component: LandingPage,
})
