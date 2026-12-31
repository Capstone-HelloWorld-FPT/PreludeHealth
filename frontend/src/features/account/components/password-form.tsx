import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"
import {
  FormProblem,
  NewPasswordFields,
  changePassword,
  problemOf,
  useLogout,
  useNewPassword,
} from "@/features/auth"

import { SettingsRow } from "./settings-row"

export function PasswordForm() {
  const navigate = useNavigate()
  const logout = useLogout()
  const [current, setCurrent] = useState("")
  const newPassword = useNewPassword()
  const change = useMutation({
    mutationFn: changePassword,
    // The API has ended the session already; this forgets it here too.
    onSuccess: async () => {
      await logout.mutateAsync()
      await navigate({ to: "/login" })
    },
  })

  return (
    <form
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        if (!newPassword.check()) return
        change.mutate({
          current_password: current,
          new_password: newPassword.password,
        })
      }}
    >
      <SettingsRow label="Đổi mật khẩu">
        <div className="space-y-4 sm:max-w-xs">
          <FormProblem>
            {newPassword.isMismatch
              ? "Mật khẩu xác nhận không khớp."
              : problemOf(change.error)}
          </FormProblem>
          <Field>
            <FieldLabel htmlFor="current-password">
              Mật khẩu hiện tại
            </FieldLabel>
            <Input
              id="current-password"
              type="password"
              autoComplete="current-password"
              required
              maxLength={128}
              value={current}
              onChange={(event) => setCurrent(event.target.value)}
            />
          </Field>
          <NewPasswordFields value={newPassword} />
          <p className="text-sm text-muted-foreground">
            Bạn sẽ bị đăng xuất khỏi mọi thiết bị, kể cả thiết bị này.
          </p>
          <Button type="submit" variant="outline" disabled={change.isPending}>
            {change.isPending ? "Đang lưu..." : "Đổi mật khẩu"}
          </Button>
        </div>
      </SettingsRow>
    </form>
  )
}
