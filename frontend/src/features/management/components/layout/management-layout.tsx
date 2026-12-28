import type { CSSProperties } from "react"
import { Outlet, useNavigate } from "@tanstack/react-router"

import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar"
import { Spinner } from "@/components/ui/spinner"
import { Toaster } from "@/components/ui/sonner"
import { useCurrentUser } from "@/features/auth"

import { PageHeading, SidebarReopen } from "./management-page-chrome"
import { ManagementSidebar } from "./management-sidebar"

// The sidebar component remembers its state in this cookie...
const SIDEBAR_COOKIE = "sidebar_state=false"

export function ManagementLayout() {
  const navigate = useNavigate()
  const { data: user, isPending } = useCurrentUser()

  if (isPending) {
    return (
      <div className="flex min-h-svh items-center justify-center">
        <Spinner aria-label="Loading" />
      </div>
    )
  }

  if (!user) {
    void navigate({ to: "/login" })
    return null
  }

  if (!user.has_completed_profile) {
    void navigate({ to: "/complete-profile" })
    return null
  }

  return (
    <SidebarProvider
      defaultOpen={!document.cookie.includes(SIDEBAR_COOKIE)}
      style={{ "--sidebar-width": "15rem" } as CSSProperties}
    >
      <ManagementSidebar user={user} />
      <SidebarInset className="min-w-0">
        <PageHeading />
        <Outlet />
        <SidebarReopen />
      </SidebarInset>
      <Toaster position="bottom-right" />
    </SidebarProvider>
  )
}
