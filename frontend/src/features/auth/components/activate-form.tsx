import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { FieldGroup } from "@/components/ui/field"

import { activateAccount } from "../api/auth"
import { ApiError } from "../api/client"
import { AcceptTerms } from "./accept-terms"
import { AuthShell } from "./auth-shell"
import { FormProblem, problemOf } from "./form-problem"
import { NewPasswordFields, useNewPassword } from "./new-password-fields"

/** Where the emailed link leads, to set the first password or a new one. The token is after "#". */
export function ActivatePage() {
  const [link] = useState(() => ({
    token: window.location.hash.slice(1),
    purpose: new URLSearchParams(window.location.search).get("for"),
  }))
  const newPassword = useNewPassword()
  const [acceptsTerms, setAcceptsTerms] = useState(false)
  const activate = useMutation({ mutationFn: activateAccount })
  const isReset = link.purpose === "reset"
  // The API also asks a staff member who is a patient as well.
  const asksForTerms =
    link.purpose === "patient" ||
    acceptsTerms ||
    (activate.error instanceof ApiError &&
      Boolean(activate.error.errors?.accepts_terms))

  if (activate.isSuccess) {
    return (
      <AuthShell
        title={isReset ? "Đã đặt lại mật khẩu" : "Đã kích hoạt tài khoản"}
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

  const problem = newPassword.isMismatch
    ? "Mật khẩu xác nhận không khớp."
    : link.token
      ? problemOf(activate.error)
      : "Đường dẫn này thiếu mã. Hãy mở lại đường dẫn trong email."
  const action = isReset ? "Đặt lại mật khẩu" : "Kích hoạt tài khoản"

  return (
    <AuthShell
      title={action}
      description={
        isReset
          ? "Đặt mật khẩu mới. Các thiết bị đang đăng nhập sẽ bị đăng xuất."
          : "Đặt mật khẩu để bắt đầu dùng tài khoản phòng khám đã tạo cho bạn."
      }
    >
      <form
        onSubmit={(event) => {
          event.preventDefault()
          if (!newPassword.check()) return
          activate.mutate({
            token: link.token,
            password: newPassword.password,
            accepts_terms: acceptsTerms,
          })
        }}
      >
        <FieldGroup>
          <FormProblem>{problem}</FormProblem>
          <NewPasswordFields value={newPassword} />
          {asksForTerms && (
            <AcceptTerms checked={acceptsTerms} onChange={setAcceptsTerms} />
          )}
          <Button
            type="submit"
            className="w-full"
            disabled={!link.token || activate.isPending}
          >
            {activate.isPending ? "Đang lưu..." : action}
          </Button>
        </FieldGroup>
      </form>
    </AuthShell>
  )
}
