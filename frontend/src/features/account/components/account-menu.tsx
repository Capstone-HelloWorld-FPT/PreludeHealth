import { useState } from "react"
import { Link, useNavigate } from "@tanstack/react-router"
import {
  ArrowLeftIcon,
  LogOutIcon,
  MoreHorizontalIcon,
  Settings2Icon,
} from "lucide-react"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { UserAvatar } from "@/components/user-avatar"
import { useLogout } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { AccountSettingsDialog } from "./account-settings-dialog"

/** The signed-in user, at the bottom of a sidebar. */
export function AccountMenu({ user }: { user: AuthUser }) {
  const navigate = useNavigate()
  const logout = useLogout()
  const { isMobile } = useSidebar()
  const [settingsOpen, setSettingsOpen] = useState(false)

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <DropdownMenu>
          <DropdownMenuTrigger
            render={<SidebarMenuButton variant="outline" className="h-10" />}
            aria-label={`Account menu for ${user.full_name}`}
          >
            <UserAvatar id={user.id} src={user.avatar_url} className="size-6" />
            <span className="min-w-0 flex-1 truncate font-medium">
              {user.full_name}
            </span>
            <MoreHorizontalIcon aria-hidden className="text-muted-foreground" />
          </DropdownMenuTrigger>
          <DropdownMenuContent
            side={isMobile ? "top" : "right"}
            align="end"
            className="w-56"
          >
            <DropdownMenuItem render={<Link to="/home" />}>
              <ArrowLeftIcon aria-hidden />
              Back to Prelude
            </DropdownMenuItem>
            <DropdownMenuItem onClick={() => setSettingsOpen(true)}>
              <Settings2Icon aria-hidden />
              Settings
            </DropdownMenuItem>
            <DropdownMenuItem
              disabled={logout.isPending}
              onClick={() =>
                logout.mutate(undefined, {
                  onSuccess: () => void navigate({ to: "/login" }),
                })
              }
            >
              <LogOutIcon aria-hidden />
              Log out
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
        <AccountSettingsDialog
          open={settingsOpen}
          onOpenChange={setSettingsOpen}
        />
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
