import { useState } from "react"
import {
  AtSignIcon,
  BanIcon,
  CopyIcon,
  KeyRoundIcon,
  LockIcon,
  LockOpenIcon,
  MailIcon,
  MoreHorizontalIcon,
  PencilIcon,
} from "lucide-react"
import { toast } from "sonner"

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

import { ChangeEmailDialog } from "@/features/auth"

import { sendPasswordLink, setWorkLock } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { StaffDialog } from "./staff-dialog"
import { UserAccessSheet } from "./user-access-sheet"
import { ViolationsSheet } from "./violations-sheet"
import type { ManagedUser } from "../../types"

export function UserRowMenu({ user }: { user: ManagedUser }) {
  const [accessOpen, setAccessOpen] = useState(false)
  const [renaming, setRenaming] = useState(false)
  const [changingEmail, setChangingEmail] = useState(false)
  const [locking, setLocking] = useState(false)
  const [violationsOpen, setViolationsOpen] = useState(false)
  // Staff lose their work instead, and only then count like anybody else.
  const mayBeSuspended =
    !user.is_super_admin &&
    (user.roles.length === 0 ||
      user.is_work_locked ||
      user.status === "suspended")
  const email = user.email
  const sendLink = useManagementMutation({
    mutationFn: () => sendPasswordLink(user.id),
    success: `Đã gửi email cho ${user.full_name}`,
  })
  const setLock = useManagementMutation({
    mutationFn: (isLocked: boolean) => setWorkLock(user.id, isLocked),
    success: user.is_work_locked
      ? `Đã mở khóa cho ${user.full_name}`
      : `Đã khóa ${user.full_name}`,
  })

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
          <DropdownMenuItem onClick={() => setRenaming(true)}>
            <PencilIcon aria-hidden />
            Sửa họ tên
          </DropdownMenuItem>
          <DropdownMenuItem
            disabled={sendLink.isPending}
            onClick={() => sendLink.mutate(undefined)}
          >
            <MailIcon aria-hidden />
            {user.is_awaiting_activation
              ? "Gửi lại email kích hoạt"
              : "Gửi đường dẫn đặt lại mật khẩu"}
          </DropdownMenuItem>
          {!user.is_super_admin && (
            <DropdownMenuItem onClick={() => setChangingEmail(true)}>
              <AtSignIcon aria-hidden />
              Đổi email đăng nhập
            </DropdownMenuItem>
          )}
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
          {mayBeSuspended && (
            <DropdownMenuItem onClick={() => setViolationsOpen(true)}>
              <BanIcon aria-hidden />
              Vi phạm điều khoản
            </DropdownMenuItem>
          )}
          {!user.is_super_admin && (
            <>
              <DropdownMenuSeparator />
              {user.is_work_locked ? (
                <DropdownMenuItem
                  disabled={setLock.isPending}
                  onClick={() => setLock.mutate(false)}
                >
                  <LockOpenIcon aria-hidden />
                  Mở khóa phần làm việc
                </DropdownMenuItem>
              ) : (
                <DropdownMenuItem
                  variant="destructive"
                  onClick={() => setLocking(true)}
                >
                  <LockIcon aria-hidden />
                  Khóa phần làm việc
                </DropdownMenuItem>
              )}
            </>
          )}
        </DropdownMenuContent>
      </DropdownMenu>
      <UserAccessSheet
        user={user}
        open={accessOpen}
        onOpenChange={setAccessOpen}
      />
      <ViolationsSheet
        user={user}
        open={violationsOpen}
        onOpenChange={setViolationsOpen}
      />
      <ChangeEmailDialog
        name={user.full_name}
        path={`/api/accounts/${user.id}/email-changes`}
        isAwaitingActivation={user.is_awaiting_activation}
        open={changingEmail}
        onOpenChange={setChangingEmail}
      />
      <StaffDialog user={user} open={renaming} onOpenChange={setRenaming} />
      <AlertDialog
        open={locking}
        onOpenChange={(open) => {
          if (!setLock.isPending) setLocking(open)
        }}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              Khóa phần làm việc của {user.full_name}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              Người này mất mọi quyền nhân viên ngay lập tức nhưng vẫn đăng nhập
              xem được hồ sơ của chính mình. Người bệnh và lịch hẹn đang có vẫn
              giữ nguyên, bạn cần chuyển cho người khác. Có thể mở khóa lại.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel disabled={setLock.isPending}>
              Hủy
            </AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={setLock.isPending}
              onClick={() =>
                setLock.mutate(true, { onSuccess: () => setLocking(false) })
              }
            >
              {setLock.isPending ? "Đang khóa…" : "Khóa"}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
