import { SquarePenIcon } from "lucide-react"

import { SidebarBrand } from "@/components/layout/sidebar-brand"
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
  SidebarTrigger,
  useSidebar,
} from "@/components/ui/sidebar"
import { AccountMenu } from "@/features/account"
import type { AuthUser } from "@/features/auth"

export function ChatSidebar({
  user,
  onNewChat,
}: {
  user: AuthUser
  onNewChat: () => void
}) {
  const { setOpenMobile } = useSidebar()

  return (
    <Sidebar collapsible="offcanvas">
      <SidebarHeader>
        <div className="flex items-center gap-1">
          <SidebarBrand to="/chat" label="Trò chuyện" />
          <SidebarTrigger className="ml-auto" aria-label="Đóng thanh bên" />
        </div>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              <SidebarMenuItem>
                <SidebarMenuButton
                  onClick={() => {
                    onNewChat()
                    setOpenMobile(false)
                  }}
                >
                  <SquarePenIcon aria-hidden />
                  <span>Cuộc trò chuyện mới</span>
                </SidebarMenuButton>
              </SidebarMenuItem>
            </SidebarMenu>
            <p className="px-2 pt-2 text-xs text-muted-foreground">
              Cuộc trò chuyện không được lưu. Tạo mới hoặc rời trang sẽ xóa cuộc
              trò chuyện hiện tại.
            </p>
          </SidebarGroupContent>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter>
        <AccountMenu user={user} />
      </SidebarFooter>

      <SidebarRail />
    </Sidebar>
  )
}
