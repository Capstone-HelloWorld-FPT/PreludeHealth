import type { CSSProperties, ReactNode } from "react"

import {
  SidebarInset,
  SidebarProvider,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar"
import { Toaster } from "@/components/ui/sonner"

import type { AuthUser } from "../types"
import { SignedIn } from "./signed-in"

// The sidebar component remembers its state in this cookie...
const SIDEBAR_COOKIE = "sidebar_state=false"

/** A signed-in area: its sidebar, and the page beside it. Anyone else is sent to sign in. */
export function AppShell({
  sidebar,
  children,
}: {
  sidebar: (user: AuthUser) => ReactNode
  children: ReactNode
}) {
  return (
    <SignedIn>
      {(user) => (
        <SidebarProvider
          defaultOpen={!document.cookie.includes(SIDEBAR_COOKIE)}
          style={{ "--sidebar-width": "15rem" } as CSSProperties}
        >
          {sidebar(user)}
          <SidebarInset className="min-w-0">
            {children}
            <SidebarReopen />
          </SidebarInset>
          <Toaster position="bottom-right" />
        </SidebarProvider>
      )}
    </SignedIn>
  )
}

// Without a header bar, this is the way back to a closed sidebar (besides Ctrl/⌘ + B)...
function SidebarReopen() {
  const { state, isMobile } = useSidebar()
  if (!isMobile && state === "expanded") return null

  return (
    <SidebarTrigger
      aria-label="Open sidebar"
      variant="outline"
      className="fixed bottom-4 left-4 z-20 bg-background shadow-md"
    />
  )
}
