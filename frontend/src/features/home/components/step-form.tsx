import { useState } from "react"
import type { FormEvent, ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"

import { errorMessage } from "../api/home"
import type { ToldVia } from "../types"
import { Choice } from "./choice"
import { GroupNote } from "./group"
import { FormError } from "./tasks/parts"

export function StepForm({
  error,
  isDisabled,
  submit,
  onSubmit,
  children,
}: {
  error: unknown
  isDisabled: boolean
  submit: string
  onSubmit: () => void
  children: ReactNode
}) {
  const send = (event: FormEvent) => {
    event.preventDefault()
    onSubmit()
  }
  return (
    <form className="space-y-3" onSubmit={send}>
      {children}
      <FormError error={error} />
      <DialogFooter>
        <Button type="submit" disabled={isDisabled}>
          {submit}
        </Button>
      </DialogFooter>
    </form>
  )
}

export const toldViaLabels: Record<ToldVia, string> = {
  app: "Qua ứng dụng",
  phone: "Gọi điện thoại",
  paper: "Bằng văn bản",
}

export const toldWays: Record<ToldVia, string> = {
  app: "Qua ứng dụng",
  phone: "Qua điện thoại",
  paper: "Bằng văn bản",
}

export function useToldVia(label: string, canTellInApp: boolean) {
  const [value, setValue] = useState<ToldVia>(canTellInApp ? "app" : "phone")
  const { app, ...elsewhere } = toldViaLabels
  const field = (
    <Choice
      label={label}
      options={
        (canTellInApp ? toldViaLabels : elsewhere) as typeof toldViaLabels
      }
      value={value}
      onChange={setValue}
    />
  )
  return { value, field }
}

export function LoadFailure({
  error,
  onRetry,
}: {
  error: unknown
  onRetry: () => void
}) {
  return (
    <GroupNote
      isAlert
      action={
        <Button variant="outline" size="sm" onClick={onRetry}>
          Thử lại
        </Button>
      }
    >
      {errorMessage(error)}
    </GroupNote>
  )
}
