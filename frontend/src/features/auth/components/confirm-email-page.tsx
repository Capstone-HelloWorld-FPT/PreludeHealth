import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { confirmEmailChange } from "../api/auth"
import { AuthShell } from "./auth-shell"
import { FormProblem, problemOf } from "./form-problem"

/** Where the link sent to a new sign-in email leads. The token is after "#". */
export function ConfirmEmailPage() {
  const [token] = useState(() => window.location.hash.slice(1))
  const [password, setPassword] = useState("")
  const confirm = useMutation({ mutationFn: confirmEmailChange })

  if (confirm.isSuccess) {
    return (
      <AuthShell
        title="Đã đổi email đăng nhập"
        description="Từ giờ hãy đăng nhập bằng email mới. Mật khẩu vẫn như cũ."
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

  return (
    <AuthShell
      title="Xác nhận email mới"
      description="Nhập mật khẩu hiện tại để đăng nhập bằng email này từ giờ."
      footer={
        <>
          Quên mật khẩu? Hãy <Link to="/forgot-password">đặt lại</Link> bằng
          email cũ trước, rồi mở lại đường dẫn này. Nhân viên thì nhờ Quản trị.
        </>
      }
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          confirm.mutate({ token, password })
        }}
      >
        <FieldGroup>
          <FormProblem>
            {token
              ? problemOf(confirm.error)
              : "Đường dẫn này thiếu mã. Hãy mở lại đường dẫn trong email."}
          </FormProblem>
          <Field>
            <FieldLabel htmlFor="confirm-password">
              Mật khẩu hiện tại
            </FieldLabel>
            <Input
              id="confirm-password"
              type="password"
              autoComplete="current-password"
              required
              maxLength={128}
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </Field>
          <Button
            type="submit"
            className="w-full"
            disabled={!token || confirm.isPending}
          >
            {confirm.isPending ? "Đang lưu..." : "Xác nhận"}
          </Button>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
