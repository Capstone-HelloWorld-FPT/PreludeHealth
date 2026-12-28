import { Outlet } from "@tanstack/react-router"

import { AppShell } from "@/features/auth"

import { ManagementSidebar } from "./management-sidebar"
import { PageHeading } from "./page-heading"

export function ManagementLayout() {
  return (
    <AppShell sidebar={(user) => <ManagementSidebar user={user} />}>
      <PageHeading />
      <Outlet />
    </AppShell>
  )
}
