import { useMutation } from "@tanstack/react-query"
import { Link, Navigate } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import { ApiError, AuthShell, useCurrentUser } from "@/features/auth"

import { authorizeStudio, studioAuthorizePath } from "../api/studio"
import type { StudioAuthorizationRequest } from "../types"

const title = "Đăng nhập Prelude Studio"

export function StudioAuthorizePage({
  request,
}: {
  request: StudioAuthorizationRequest | null
}) {
  const { data: user, isPending, isError } = useCurrentUser()
  const authorize = useMutation({
    mutationFn: authorizeStudio,
    onSuccess: (callbackUrl) => window.location.replace(callbackUrl),
  })

  if (!request) {
    return (
      <AuthShell
        title={title}
        description="Liên kết không đầy đủ. Hãy bắt đầu lại từ Prelude Studio."
      >
        {null}
      </AuthShell>
    )
  }

  if (isPending) {
    return (
      <AuthShell title={title} description="Đang tải tài khoản của bạn...">
        {null}
      </AuthShell>
    )
  }

  if (isError) {
    return (
      <AuthShell
        title={title}
        description="Không tải được tài khoản của bạn. Hãy tải lại trang này."
      >
        {null}
      </AuthShell>
    )
  }

  if (!user) {
    return (
      <Navigate
        to="/login"
        search={{ redirect: studioAuthorizePath(request) }}
        replace
      />
    )
  }

  return (
    <AuthShell
      title={title}
      description={
        <>
          Prelude Studio trên máy tính này sẽ hoạt động bằng tài khoản{" "}
          <b>{user.email}</b>. Chỉ tiếp tục nếu bạn vừa bắt đầu đăng nhập từ ứng
          dụng.
        </>
      }
    >
      <div className="flex flex-col gap-4">
        {authorize.isError ? (
          <p
            role="alert"
            className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
          >
            {authorize.error instanceof ApiError &&
            authorize.error.status === 403
              ? "Tài khoản của bạn không có quyền dùng Prelude Studio. Hãy liên hệ quản trị viên để được cấp quyền truy cập hướng dẫn chuyên môn."
              : "Hiện chưa đăng nhập được. Bạn thử lại sau."}
          </p>
        ) : null}
        <Button
          type="button"
          className="w-full"
          disabled={authorize.isPending || authorize.isSuccess}
          onClick={() => authorize.mutate(request)}
        >
          {authorize.isPending || authorize.isSuccess
            ? "Đang mở Prelude Studio..."
            : "Tiếp tục"}
        </Button>
        <Button
          variant="outline"
          className="w-full"
          nativeButton={false}
          render={<Link to="/home" />}
        >
          Hủy
        </Button>
      </div>
    </AuthShell>
  )
}
