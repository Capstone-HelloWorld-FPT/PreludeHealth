import { useState } from "react"
import type { FormEvent, ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { cn } from "@/lib/utils"

import { errorMessage } from "../api/home"
import { checkFields } from "../field-check"
import { toldNote } from "../told-notes"
import type { ToldNews } from "../told-notes"
import type { ToldVia } from "../types"
import { Choice } from "./choice"
import { GroupNote } from "./group"
import { RequiredNote } from "./required-note"
import { FormError } from "./tasks/parts"

export const popupFields =
  "[&_[aria-live]]:px-0 [&_[data-field]>label]:px-0 [&_[data-field]>p]:px-0 [&_[role=radiogroup]]:px-0 [&>label]:px-0 [&>p]:px-0"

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
    <form className={cn("space-y-3", popupFields)} noValidate onSubmit={send}>
      {children}
      <FormError error={error} />
      <RequiredNote />
      <DialogFooter>
        <Button type="submit" disabled={isDisabled}>
          {submit}
        </Button>
      </DialogFooter>
    </form>
  )
}

export const toldViaLabels: Record<ToldVia, string> = {
  app: "Ứng dụng",
  phone: "Điện thoại",
  paper: "Văn bản",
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
