import { useEffect, useState, useSyncExternalStore } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import {
  AlertDialog,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { authKeys, authQueries, unlockSession } from "../api/auth"
import { ApiError } from "../api/client"
import { useLogout } from "../hooks/use-auth"
import { isLocked, noteInput, onIdleChange, startCounting } from "../idle"
import { FormProblem, problemOf } from "./form-problem"

const INPUTS = ["pointerdown", "pointermove", "keydown", "wheel", "touchstart"]

/** Covers the page once a staff member has left the computer. What they were typing stays underneath. */
export function IdleLock({ name }: { name: string }) {
  const { data } = useQuery(authQueries.idleLock())
  const minutes = data?.minutes ?? null
  const isCovered = useSyncExternalStore(onIdleChange, () => isLocked(minutes))

  useEffect(() => {
    if (minutes === null) return
    const note = () => noteInput(minutes)
    const options = { capture: true, passive: true }
    for (const input of INPUTS) window.addEventListener(input, note, options)
    return () => {
      for (const input of INPUTS)
        window.removeEventListener(input, note, options)
    }
  }, [minutes])

  return (
    <AlertDialog open={isCovered}>
      <AlertDialogContent
        // Above the toasts too, which may name a patient.
        className="top-0 left-0 z-[2147483647] h-svh max-w-none! translate-none place-content-center rounded-none bg-background"
        // Escape would close a form underneath and lose what it holds.
        onKeyDown={(event) => event.stopPropagation()}
      >
        <UnlockForm name={name} />
      </AlertDialogContent>
    </AlertDialog>
  )
}

function UnlockForm({ name }: { name: string }) {
  const queryClient = useQueryClient()
  const logout = useLogout()
  const [password, setPassword] = useState("")
  const unlock = useMutation({
    mutationFn: unlockSession,
    onSuccess: () => {
      startCounting()
      // Whatever loaded meanwhile was refused.
      void queryClient.invalidateQueries()
    },
    onError: (error) => {
      // The session has ended: this sends them to sign in.
      if (error instanceof ApiError && error.status === 401) {
        void queryClient.invalidateQueries({ queryKey: authKeys.me })
      }
    },
  })

  return (
    <form
      className="w-full max-w-sm space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        unlock.mutate(password)
      }}
    >
      <AlertDialogTitle>Màn hình đã khóa</AlertDialogTitle>
      <AlertDialogDescription>
        {name}, hãy nhập mật khẩu để tiếp tục. Nội dung đang nhập dở vẫn được
        giữ.
      </AlertDialogDescription>
      <FormProblem>{problemOf(unlock.error ?? logout.error)}</FormProblem>
      <Field>
        <FieldLabel htmlFor="unlock-password">Mật khẩu</FieldLabel>
        <Input
          id="unlock-password"
          type="password"
          autoComplete="current-password"
          autoFocus
          required
          maxLength={128}
          value={password}
          onChange={(event) => setPassword(event.target.value)}
        />
      </Field>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={unlock.isPending}>
          {unlock.isPending ? "Đang mở..." : "Mở khóa"}
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={logout.isPending}
          onClick={() => logout.mutate()}
        >
          Đăng xuất
        </Button>
      </div>
    </form>
  )
}
