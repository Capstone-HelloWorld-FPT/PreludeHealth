import { useQuery } from "@tanstack/react-query"
import { Link, useLocation } from "@tanstack/react-router"

import { SidebarBrand } from "@/components/layout/sidebar-brand"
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
import { AccountMenu } from "@/features/account"
import type { AuthUser } from "@/features/auth"

import { managementQueries } from "../../api/management"
import { MANAGEMENT_HOME, isNavActive, navSections } from "./nav-items"
import type { NavItem } from "./nav-items"

export function ManagementSidebar({ user }: { user: AuthUser }) {
  return (
    <Sidebar collapsible="offcanvas">
      <SidebarHeader>
        <div className="flex items-center gap-1">
          <SidebarBrand to={MANAGEMENT_HOME} label="Management" />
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
    select: (users) => users.filter((user) => !user.email_verified_at).length,
  })
  return data ?? 0
}
