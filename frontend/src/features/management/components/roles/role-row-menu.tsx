import { useState } from "react"
import { MoreHorizontalIcon, PencilIcon, Trash2Icon } from "lucide-react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

import { deleteRole } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { RoleSheet } from "./role-sheet"
import type { Role } from "../../types"

export function RoleRowMenu({ role }: { role: Role }) {
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const remove = useManagementMutation({
    mutationFn: () => deleteRole(role.id),
    success: `Đã xóa ${role.label}`,
  })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="action" size="icon-sm" />}
        >
          <span className="sr-only">Thao tác cho {role.label}</span>
          <MoreHorizontalIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" className="w-52">
          <DropdownMenuItem onClick={() => setEditing(true)}>
            <PencilIcon aria-hidden />
            Sửa &amp; quyền
          </DropdownMenuItem>
          {!role.is_default && (
            <>
              <DropdownMenuSeparator />
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setDeleting(true)}
              >
                <Trash2Icon aria-hidden />
                Xóa vai trò
              </DropdownMenuItem>
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      <RoleSheet roleId={role.id} open={editing} onOpenChange={setEditing} />

      <AlertDialog
        open={deleting}
        onOpenChange={(open) => {
          if (!remove.isPending) setDeleting(open)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Xóa {role.label}?</AlertDialogTitle>
            <AlertDialogDescription>
              Người dùng đang giữ vai trò này và các vai trò kế thừa từ nó sẽ
              mất quyền ngay lập tức. Không thể hoàn tác.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={remove.isPending}>
              Hủy
            </AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={remove.isPending}
              onClick={() =>
                remove.mutate(undefined, {
                  onSuccess: () => setDeleting(false),
                })
              }
            >
              {remove.isPending ? "Đang xóa…" : "Xóa vai trò"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
