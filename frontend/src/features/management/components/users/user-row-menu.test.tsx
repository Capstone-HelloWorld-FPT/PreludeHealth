import { screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { expect, it, vi } from "vitest"

import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { StaffDialog } from "./staff-dialog"
import { UserRowMenu } from "./user-row-menu"
import type { ManagedUser } from "../../types"

const user: ManagedUser = {
  id: 7,
  first_name: "Test",
  last_name: "User",
  full_name: "Test User",
  email: "user@example.test",
  status: "active",
  created_at: "2026-01-01T00:00:00Z",
  is_super_admin: false,
  is_work_locked: false,
  is_awaiting_activation: false,
  roles: [],
}
const LOCK = "/api/accounts/7/work-lock"

const openMenu = () =>
  userEvent.click(screen.getByRole("button", { name: /Thao tác cho/ }))

it("locks somebody's work only after a confirmation", async () => {
  const api = stubApi({ [`PUT ${LOCK}`]: { status: 204 } })
  renderWithClient(<UserRowMenu user={user} />)
  await openMenu()
  await userEvent.click(
    await screen.findByRole("menuitem", { name: "Khóa phần làm việc" })
  )
  expect(api.requests).toEqual([])
  await userEvent.click(await screen.findByRole("button", { name: "Khóa" }))
  await waitFor(() => expect(api.count(`PUT ${LOCK}`)).toBe(1))
})

it("asks for the new email, which gets the link", async () => {
  const CHANGE = "POST /api/accounts/7/email-changes"
  const api = stubApi({ [CHANGE]: { status: 204 } })
  renderWithClient(<UserRowMenu user={user} />)
  await openMenu()
  await userEvent.click(
    await screen.findByRole("menuitem", { name: "Đổi email đăng nhập" })
  )
  await userEvent.type(
    await screen.findByLabelText("Email mới"),
    "new@example.test"
  )
  await userEvent.click(
    screen.getByRole("button", { name: "Gửi đường dẫn xác nhận" })
  )
  expect(await screen.findByText("Đã gửi email")).toBeInTheDocument()
  expect(api.requests).toContainEqual({
    route: CHANGE,
    body: { email: "new@example.test" },
  })
})

it("sends a link for a new password, or the first one", async () => {
  const LINK = "POST /api/accounts/7/password-links"
  const api = stubApi({ [LINK]: { status: 204 } })
  const { unmount } = renderWithClient(<UserRowMenu user={user} />)
  await openMenu()
  await userEvent.click(
    await screen.findByRole("menuitem", {
      name: "Gửi đường dẫn đặt lại mật khẩu",
    })
  )
  await waitFor(() => expect(api.count(LINK)).toBe(1))
  unmount()

  renderWithClient(
    <UserRowMenu user={{ ...user, is_awaiting_activation: true }} />
  )
  await openMenu()
  expect(await screen.findByText("Gửi lại email kích hoạt")).toBeInTheDocument()
})

it("shows a taken email beside its field and keeps the dialog open", async () => {
  const onOpenChange = vi.fn()
  stubApi({
    "POST /api/accounts": {
      status: 422,
      body: {
        errors: [{ location: "body.email", message: "Đã có tài khoản." }],
      },
    },
  })
  renderWithClient(<StaffDialog open onOpenChange={onOpenChange} />)
  await userEvent.type(screen.getByLabelText("Họ"), "Tran")
  await userEvent.type(screen.getByLabelText("Tên"), "Binh")
  await userEvent.type(screen.getByLabelText("Email"), "binh@example.test")
  await userEvent.click(screen.getByRole("button", { name: "Tạo tài khoản" }))
  expect(await screen.findByText("Đã có tài khoản.")).toBeInTheDocument()
  expect(onOpenChange).not.toHaveBeenCalled()
})
