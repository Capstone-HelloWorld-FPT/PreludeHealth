import { useState } from "react"
import { useMutation, useQueryClient } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Field, FieldLabel } from "@/components/ui/field"
import { Input } from "@/components/ui/input"

import { apiFetch } from "../api/client"
import { FormProblem, problemOf } from "./form-problem"

type Whose = {
  name: string
  /** Where the API takes the change, such as `/api/patients/1/email-changes`. */
  path: string
  isAwaitingActivation?: boolean
}

/** Asks for somebody's new sign-in email, which gets a link to confirm it. */
export function ChangeEmailDialog({
  open,
  onOpenChange,
  ...whose
}: Whose & { open: boolean; onOpenChange: (open: boolean) => void }) {
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <ChangeEmailForm {...whose} onDone={() => onOpenChange(false)} />
      </DialogContent>
    </Dialog>
  )
}

function ChangeEmailForm({
  name,
  path,
  isAwaitingActivation = false,
  onDone,
}: Whose & { onDone: () => void }) {
  const queryClient = useQueryClient()
  const [email, setEmail] = useState("")
  const change = useMutation({
    mutationFn: () =>
      apiFetch<void>(path, {
        method: "POST",
        body: JSON.stringify({ email: email.trim() }),
      }),
    onSuccess: () => queryClient.invalidateQueries(),
  })

  if (change.isSuccess) {
    return (
      <>
        <DialogHeader>
          <DialogTitle>Đã gửi email</DialogTitle>
          <DialogDescription>
            {isAwaitingActivation
              ? `Đường dẫn kích hoạt đã được gửi đến ${email.trim()}. Đường dẫn cũ không dùng được nữa.`
              : `${name} cần mở đường dẫn gửi đến ${email.trim()} trong 24 giờ và nhập mật khẩu hiện tại. Đến lúc đó vẫn đăng nhập bằng email cũ.`}
          </DialogDescription>
        </DialogHeader>
        <DialogFooter>
          <Button onClick={onDone}>Xong</Button>
        </DialogFooter>
      </>
    )
  }

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        // React also hands it to the form this dialog was opened from.
        event.stopPropagation()
        change.mutate()
      }}
    >
      <DialogHeader>
        <DialogTitle>Đổi email đăng nhập</DialogTitle>
        <DialogDescription>
          Hãy kiểm tra giấy tờ của {name}, rồi đọc lại email mới cho họ xác nhận
          trước khi gửi.
        </DialogDescription>
      </DialogHeader>
      <FormProblem>{problemOf(change.error)}</FormProblem>
      <Field>
        <FieldLabel htmlFor="new-email">Email mới</FieldLabel>
        <Input
          id="new-email"
          type="email"
          autoComplete="off"
          required
          maxLength={255}
          value={email}
          onChange={(event) => setEmail(event.target.value)}
        />
      </Field>
      <DialogFooter>
        <Button type="submit" disabled={change.isPending}>
          {change.isPending ? "Đang gửi..." : "Gửi đường dẫn xác nhận"}
        </Button>
      </DialogFooter>
    </form>
  )
}
