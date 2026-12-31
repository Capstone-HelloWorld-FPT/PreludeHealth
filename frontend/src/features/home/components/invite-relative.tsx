import { Button } from "@/components/ui/button"

import { useChange } from "../api/home"
import { formatMoment } from "../clinic-time"
import { Group, GroupNote } from "./group"
import { FormError } from "./tasks/parts"

type Invitation = { code: string; expires_at: string }

/** A code with which one relative signs up. It is shown once: the server keeps only its hash. */
export function InviteRelative() {
  const invite = useChange<{ invitation: Invitation }>()
  const made = invite.data?.invitation

  return (
    <Group title="Mời người nhà">
      <GroupNote
        action={
          <Button
            variant="outline"
            size="sm"
            disabled={invite.isPending}
            onClick={() =>
              invite.mutate({
                method: "POST",
                path: "/api/caregiver-invitations",
              })
            }
          >
            {made ? "Tạo mã khác" : "Tạo mã mời"}
          </Button>
        }
      >
        {made ? (
          <>
            Mã mời:{" "}
            <strong className="font-mono text-foreground">{made.code}</strong>.
            Dùng cho một người, đến {formatMoment(made.expires_at)}. Hãy ghi lại
            vì mã chỉ hiện một lần.
          </>
        ) : (
          "Người nhà cần mã mời của bạn để đăng ký tài khoản. Có mã chưa có nghĩa là xem được hồ sơ của bạn."
        )}
      </GroupNote>
      <FormError error={invite.error} />
    </Group>
  )
}
