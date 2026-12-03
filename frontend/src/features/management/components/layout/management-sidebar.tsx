import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useLocation, useNavigate } from "@tanstack/react-router"
import {
  ArrowLeftIcon,
  LogOutIcon,
  MoreHorizontalIcon,
  Settings2Icon,
} from "lucide-react"

import { PreludeWordmark, StrideSymbol } from "@/components/layout/wordmark"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar"
import { UserAvatar } from "@/components/user-avatar"
import { AccountSettingsDialog } from "@/features/account"
import { useLogout } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { managementQueries } from "../../api/management"
import { MANAGEMENT_HOME, isNavActive, navSections } from "./nav-items"
import type { NavItem } from "./nav-items"

export function ManagementSidebar({ user }: { user: AuthUser }) {
  return (
    <Sidebar collapsible="offcanvas">
      <SidebarHeader>
        <div className="flex items-center gap-1">
          <BrandLink />
          <SidebarTrigger className="ml-auto" aria-label="Close sidebar" />
        </div>
      </SidebarHeader>

      <SidebarContent>
        {navSections.map(({ label, items }, index) => (
          <SidebarGroup key={label}>
            {index > 0 && (
              <SidebarGroupLabel render={<h2 />}>{label}</SidebarGroupLabel>
            )}
            <SidebarGroupContent>
              <nav aria-label={label}>
                <SidebarMenu>
                  {items.map((item) => (
                    <NavLink key={item.to} item={item} />
                  ))}
                </SidebarMenu>
              </nav>
            </SidebarGroupContent>
          </SidebarGroup>
        ))}
      </SidebarContent>

      <SidebarFooter>
        <AccountMenu user={user} />
      </SidebarFooter>

      <SidebarRail />
    </Sidebar>
  )
}

function BrandLink() {
  const { setOpenMobile } = useSidebar()

  return (
    <Link
      to={MANAGEMENT_HOME}
      onClick={() => setOpenMobile(false)}
      aria-label="Prelude Management"
      className="flex min-w-0 items-center gap-2 rounded-xl px-1 py-0.5 text-ink outline-none focus-visible:ring-3 focus-visible:ring-sidebar-ring"
    >
      <StrideSymbol className="size-6 shrink-0" />
      <PreludeWordmark className="h-[11px] w-auto shrink-0" />
      <span className="truncate text-sm font-semibold">Management</span>
    </Link>
  )
}

function NavLink({
  item: { to, label, icon: Icon, pendingBadge },
}: {
  item: NavItem
}) {
  const { pathname } = useLocation()
  const { setOpenMobile } = useSidebar()
  const active = isNavActive(to, pathname)
  const count = usePendingAccounts(pendingBadge === true)

  return (
    <SidebarMenuItem>
      <SidebarMenuButton
        isActive={active}
        render={
          <Link
            to={to}
            aria-current={active ? "page" : undefined}
            onClick={() => setOpenMobile(false)}
          />
        }
      >
        <Icon aria-hidden />
        <span>{label}</span>
      </SidebarMenuButton>
      {count > 0 && (
        <SidebarMenuBadge title={`${count} awaiting email verification`}>
          {count > 99 ? "99+" : count}
        </SidebarMenuBadge>
      )}
    </SidebarMenuItem>
  )
}

function usePendingAccounts(enabled: boolean) {
  const { data } = useQuery({
    ...managementQueries.users(),
    enabled,
    retry: false,
    select: (users) => users.filter((user) => !user.email_verified).length,
  })
  return data ?? 0
}

function AccountMenu({ user }: { user: AuthUser }) {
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
