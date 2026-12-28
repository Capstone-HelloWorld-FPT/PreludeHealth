import { useState } from "react"
import type { ComponentProps, ReactElement, ReactNode } from "react"
import { useNavigate } from "@tanstack/react-router"
import { LogOutIcon, Settings2Icon } from "lucide-react"

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { useLogout } from "@/features/auth"
import type { AuthUser } from "@/features/auth"

import { AccountSettingsDialog } from "./account-settings-dialog"

/** The account's settings and sign-out, behind any trigger. */
export function AccountDropdown({
  user,
  trigger,
  side,
  firstItems,
  children,
}: {
  user: AuthUser
  trigger: ReactElement
  side?: ComponentProps<typeof DropdownMenuContent>["side"]
  firstItems?: ReactNode
  /** What the trigger shows. */
  children: ReactNode
}) {
  const navigate = useNavigate()
  const logout = useLogout()
  const [settingsOpen, setSettingsOpen] = useState(false)

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={trigger}
          aria-label={`Menu tài khoản của ${user.full_name}`}
        >
          {children}
        </DropdownMenuTrigger>
        <DropdownMenuContent side={side} align="end" className="w-56">
          {firstItems}
          <DropdownMenuItem onClick={() => setSettingsOpen(true)}>
            <Settings2Icon aria-hidden />
            Cài đặt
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
            Đăng xuất
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <AccountSettingsDialog
        open={settingsOpen}
        onOpenChange={setSettingsOpen}
      />
    </>
  )
}
