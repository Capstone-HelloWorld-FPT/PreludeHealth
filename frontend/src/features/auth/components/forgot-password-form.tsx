import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { forgotPassword, resetPassword } from "../api/auth"
import { AuthShell } from "./auth-shell"
import { FormProblem, problemOf } from "./form-problem"
import { NewPasswordFields, useNewPassword } from "./new-password-fields"

const footer = (
  <>
    Nhân viên phòng khám: hãy nhờ Quản trị gửi đường dẫn đặt lại mật khẩu. Người
    bệnh, người nhà không nhận được mã: hãy đến quầy lễ tân.
  </>
)

/** Asks for a code by email, then for the code and a new password. */
export function ForgotPasswordPage() {
  const [email, setEmail] = useState("")
  const [code, setCode] = useState("")
  const newPassword = useNewPassword()
  const send = useMutation({ mutationFn: forgotPassword })
  const reset = useMutation({ mutationFn: resetPassword })

  if (reset.isSuccess) {
    return (
      <AuthShell
        title="Đã đặt lại mật khẩu"
        description="Các thiết bị khác đã bị đăng xuất. Bạn có thể đăng nhập bằng mật khẩu mới."
      >
        <Button
          className="w-full"
          nativeButton={false}
          render={<Link to="/login" />}
        >
          Đăng nhập
        </Button>
      </AuthShell>
    )
  }

  if (!send.isSuccess) {
    return (
      <AuthShell
        title="Quên mật khẩu"
        description="Nhập email của bạn để nhận mã đặt lại mật khẩu."
        footer={footer}
      >
        <form
          onSubmit={(event) => {
            event.preventDefault()
            send.mutate(email.trim())
          }}
        >
          <FieldGroup>
            <FormProblem>{problemOf(send.error)}</FormProblem>
            <Field>
              <FieldLabel htmlFor="forgot-email">Email</FieldLabel>
              <Input
                id="forgot-email"
                type="email"
                autoComplete="email"
                required
                value={email}
                onChange={(event) => setEmail(event.target.value)}
              />
            </Field>
            <Button type="submit" className="w-full" disabled={send.isPending}>
              {send.isPending ? "Đang gửi..." : "Gửi mã"}
            </Button>
          </FieldGroup>
        </form>
      </AuthShell>
    )
  }

  return (
    <AuthShell
      title="Đặt lại mật khẩu"
      description={`Nếu ${email.trim()} có tài khoản, chúng tôi đã gửi mã gồm 6 chữ số. Mã có hiệu lực trong 5 phút.`}
      footer={footer}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          if (!newPassword.check()) return
          reset.mutate({
            email: email.trim(),
            code,
            password: newPassword.password,
          })
        }}
      >
        <FieldGroup>
          <FormProblem>
            {newPassword.isMismatch
              ? "Mật khẩu xác nhận không khớp."
              : problemOf(reset.error)}
          </FormProblem>
          <Field>
            <FieldLabel htmlFor="reset-code">Mã trong email</FieldLabel>
            <Input
              id="reset-code"
              inputMode="numeric"
              autoComplete="one-time-code"
              required
              pattern="[0-9]{6}"
              title="Mã gồm 6 chữ số"
              maxLength={6}
              value={code}
              onChange={(event) => setCode(event.target.value)}
            />
          </Field>
          <NewPasswordFields value={newPassword} />
          <Button type="submit" className="w-full" disabled={reset.isPending}>
            {reset.isPending ? "Đang lưu..." : "Đặt lại mật khẩu"}
          </Button>
          <Button
            type="button"
            variant="ghost"
            className="w-full"
            onClick={() => {
              setCode("")
              reset.reset()
              send.reset()
            }}
          >
            Gửi mã khác
          </Button>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
