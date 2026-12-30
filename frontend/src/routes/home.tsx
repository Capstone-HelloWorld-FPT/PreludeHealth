import { createFileRoute } from "@tanstack/react-router"

import { MyComplaints } from "@/features/complaints"
import { MyDataRequests } from "@/features/data-requests"
import { HomePage } from "@/features/home"
import { site } from "@/lib/site"

export const Route = createFileRoute("/home")({
  head: () => ({
    meta: [
      { title: `Trang chủ — ${site.name}` },
      { name: "robots", content: "noindex" },
    ],
  }),
  component: Home,
})

function Home() {
  return (
    <HomePage
      patientSection={
        <>
          <MyComplaints />
          <MyDataRequests />
        </>
      }
    />
  )
}
