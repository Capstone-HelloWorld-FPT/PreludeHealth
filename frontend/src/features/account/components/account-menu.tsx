import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon, MoreHorizontalIcon } from "lucide-react"

import { DropdownMenuItem } from "@/components/ui/dropdown-menu"
import {
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  useSidebar,
} from "@/components/ui/sidebar"
import { AccountAvatar } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { AccountDropdown } from "./account-dropdown"

/** The signed-in user, at the bottom of a sidebar. */
export function AccountMenu({ user }: { user: AuthUser }) {
  const { isMobile } = useSidebar()

  return (
    <SidebarMenu>
      <SidebarMenuItem>
        <AccountDropdown
          user={user}
          trigger={<SidebarMenuButton variant="outline" className="h-10" />}
          side={isMobile ? "top" : "right"}
          firstItems={
            <DropdownMenuItem render={<Link to="/home" />}>
              <ArrowLeftIcon aria-hidden />
              Back to Prelude
            </DropdownMenuItem>
          }
        >
          <AccountAvatar user={user} className="size-6" />
          <span className="min-w-0 flex-1 truncate font-medium">
            {user.full_name}
          </span>
          <MoreHorizontalIcon aria-hidden className="text-muted-foreground" />
        </AccountDropdown>
      </SidebarMenuItem>
    </SidebarMenu>
  )
}
