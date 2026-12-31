import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { activateAccount } from "../api/auth"
import { ApiError } from "../api/client"
import { AuthShell } from "./auth-shell"

/** Where the emailed link leads: a staff member sets their first password. The token is after "#". */
export function ActivatePage() {
  const [token] = useState(() => window.location.hash.slice(1))
  const [password, setPassword] = useState("")
  const [repeated, setRepeated] = useState("")
  const [mismatch, setMismatch] = useState(false)
  const activate = useMutation({ mutationFn: activateAccount })

  if (activate.isSuccess) {
    return (
      <AuthShell
        title="Đã kích hoạt tài khoản"
        description="Bạn có thể đăng nhập bằng email và mật khẩu vừa đặt."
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

  const problem = mismatch
    ? "Mật khẩu xác nhận không khớp."
    : !token
      ? "Đường dẫn này thiếu mã kích hoạt. Hãy mở lại đường dẫn trong email."
      : activate.error instanceof ApiError
        ? activate.error.message
        : activate.isError
          ? "Hiện chưa kích hoạt được tài khoản. Bạn thử lại sau."
          : null

  return (
    <AuthShell
      title="Kích hoạt tài khoản"
      description="Đặt mật khẩu để bắt đầu dùng tài khoản nhân viên."
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          setMismatch(password !== repeated)
          if (password === repeated) activate.mutate({ token, password })
        }}
      >
        <FieldGroup>
          {problem && (
            <p
              role="alert"
              className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
            >
              {problem}
            </p>
          )}
          <Field>
            <FieldLabel htmlFor="new-password">
              Mật khẩu (ít nhất 8 ký tự)
            </FieldLabel>
            <Input
              id="new-password"
              type="password"
              autoComplete="new-password"
              required
              minLength={8}
              maxLength={128}
              value={password}
              onChange={(event) => setPassword(event.target.value)}
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="repeat-password">Xác nhận mật khẩu</FieldLabel>
            <Input
              id="repeat-password"
              type="password"
              autoComplete="new-password"
              required
              value={repeated}
              onChange={(event) => setRepeated(event.target.value)}
            />
          </Field>
          <Button
            type="submit"
            className="w-full"
            disabled={!token || activate.isPending}
          >
            {activate.isPending ? "Đang kích hoạt..." : "Kích hoạt tài khoản"}
          </Button>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
