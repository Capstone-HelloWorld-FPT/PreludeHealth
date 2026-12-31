import { fireEvent, screen, waitFor } from "@testing-library/react"
import userEvent from "@testing-library/user-event"
import { beforeEach, expect, it } from "vitest"

import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog"
import { stubApi } from "@/test/api"
import { renderWithClient } from "@/test/render"

import { apiFetch } from "../api/client"
import { startCounting } from "../idle"
import { IdleLock } from "./idle-lock"

const LIMIT = "GET /api/auth/idle-lock"
const UNLOCK = "POST /api/auth/session/unlock"
const KEY = "prelude-last-input"
const cover = () => screen.queryByText("Màn hình đã khóa")
const leaveFor = (minutes: number) =>
  localStorage.setItem(KEY, String(Date.now() - minutes * 60_000))

beforeEach(startCounting)

it("covers the page after the time is up, and keeps the form underneath", async () => {
  const api = stubApi({
    [LIMIT]: { body: { minutes: 15 } },
    [UNLOCK]: { status: 204 },
  })
  renderWithClient(
    <>
      <Dialog defaultOpen>
        <DialogContent>
          <DialogTitle>Phiếu khám</DialogTitle>
          <input aria-label="Ghi chú" defaultValue="đang nhập dở" />
        </DialogContent>
      </Dialog>
      <IdleLock name="An" />
    </>
  )
  await waitFor(() => expect(api.count(LIMIT)).toBe(1))
  expect(cover()).toBeNull()

  // Moving the mouse too late doesn't open it again.
  leaveFor(16)
  await waitFor(() => {
    fireEvent.pointerMove(window)
    fireEvent.focus(window)
    expect(cover()).toBeInTheDocument()
  })

  await userEvent.type(screen.getByLabelText("Mật khẩu"), "secret{Escape}")
  expect(cover()).toBeInTheDocument()
  await userEvent.click(screen.getByRole("button", { name: "Mở khóa" }))
  await waitFor(() => expect(cover()).toBeNull())
  expect(api.requests).toContainEqual({
    route: UNLOCK,
    body: { password: "secret" },
  })
  expect(screen.getByLabelText("Ghi chú")).toHaveValue("đang nhập dở")
})

it("covers the page when the API says the session is locked", async () => {
  stubApi({
    [LIMIT]: { body: { minutes: 15 } },
    "GET /api/patients": { status: 403, body: { code: "session_locked" } },
  })
  renderWithClient(<IdleLock name="An" />)
  await expect(apiFetch("/api/patients")).rejects.toThrow()
  expect(await screen.findByText("Màn hình đã khóa")).toBeInTheDocument()
})

it("starts counting in a session that has no time yet", () => {
  localStorage.removeItem(KEY)
  stubApi({ [LIMIT]: { body: { minutes: 15 } } })
  renderWithClient(<IdleLock name="An" />)
  expect(localStorage.getItem(KEY)).not.toBeNull()
})

it("never covers the page of someone who isn't staff", async () => {
  const api = stubApi({ [LIMIT]: { body: { minutes: null } } })
  leaveFor(600)
  renderWithClient(<IdleLock name="An" />)
  await waitFor(() => expect(api.count(LIMIT)).toBe(1))
  fireEvent.focus(window)
  expect(cover()).toBeNull()
})
