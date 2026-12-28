import { useState } from "react"
import { CopyIcon, KeyRoundIcon, MoreHorizontalIcon } from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

import { UserAccessSheet } from "./user-access-sheet"
import type { ManagedUser } from "../../types"

export function UserRowMenu({ user }: { user: ManagedUser }) {
  const [accessOpen, setAccessOpen] = useState(false)
  const email = user.email

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="action" size="icon-sm" />}
        >
          <span className="sr-only">Thao tác cho {user.full_name}</span>
          <MoreHorizontalIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-56">
          <DropdownMenuItem onClick={() => setAccessOpen(true)}>
            <KeyRoundIcon aria-hidden />
            Vai trò &amp; quyền
          </DropdownMenuItem>
          {email && (
            <DropdownMenuItem
              onClick={() =>
                void navigator.clipboard
                  .writeText(email)
                  .then(() => toast.success("Đã sao chép email"))
              }
            >
              <CopyIcon aria-hidden />
              Sao chép email
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <UserAccessSheet
        user={user}
        open={accessOpen}
        onOpenChange={setAccessOpen}
      />
    </>
  )
}
