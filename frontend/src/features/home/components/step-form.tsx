import { useState } from "react"
import type { FormEvent, ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"

import { errorMessage } from "../api/home"
import { checkFields } from "../field-check"
import { toldNote } from "../told-notes"
import type { ToldNews } from "../told-notes"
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
  const send = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (checkFields(event.currentTarget.elements)) onSubmit()
  }
  return (
    <form className="space-y-3" noValidate onSubmit={send}>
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

export function ToldNote({ children }: { children: ReactNode }) {
  return (
    <p aria-live="polite" className="px-3 text-xs text-muted-foreground">
      {children}
    </p>
  )
}

export function useToldVia({
  label,
  canTellInApp,
  news,
  person,
  wanted,
}: {
  label: string
  canTellInApp: boolean
  news: ToldNews
  person: string
  wanted?: ToldVia | null
}) {
  const usual = canTellInApp ? "app" : "phone"
  const isOffered = wanted && (wanted !== "app" || canTellInApp)
  const [value, setValue] = useState<ToldVia>(isOffered ? wanted : usual)
  const { app, ...elsewhere } = toldViaLabels
  const field = (
    <div className="space-y-1">
      <Choice
        label={label}
        options={
          (canTellInApp ? toldViaLabels : elsewhere) as typeof toldViaLabels
        }
        value={value}
        onChange={setValue}
      />
      <ToldNote>{toldNote(value, news, person, canTellInApp)}</ToldNote>
    </div>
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
