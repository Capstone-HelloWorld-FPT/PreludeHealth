import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { useCurrentUser } from "@/features/auth"

import { AvatarEditor } from "./avatar-editor"
import { PasswordForm } from "./password-form"
import { ProfileForm } from "./profile-form"

/** Personal details and profile photo, in a wide dialog any signed-in page can open. */
export function AccountSettingsDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { data: user } = useCurrentUser()

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="gap-0 p-0 sm:max-w-3xl">
        <DialogHeader className="border-b px-6 py-5 sm:px-8">
          <DialogTitle className="text-lg">Cài đặt</DialogTitle>
          <DialogDescription>
            Ảnh đại diện, thông tin cá nhân và mật khẩu của bạn.
          </DialogDescription>
        </DialogHeader>
        {user ? (
          <div className="px-6 pb-8 sm:px-8">
            <AvatarEditor user={user} />
            <ProfileForm
              key={user.id}
              user={user}
              onCancel={() => onOpenChange(false)}
            />
            <PasswordForm />
          </div>
        ) : null}
      </DialogContent>
    </Dialog>
  )
}
