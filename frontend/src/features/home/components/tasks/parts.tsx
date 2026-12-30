import { useId } from "react"
import type { ReactNode } from "react"
import type { UseQueryResult } from "@tanstack/react-query"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Skeleton } from "@/components/ui/skeleton"
import { Textarea } from "@/components/ui/textarea"

import { errorMessage } from "../../api/home"
import { Labelled } from "../labelled"

export function FormError({ error }: { error: unknown }) {
  if (!error) return null
  return (
    <Alert variant="destructive">
      <AlertDescription>{errorMessage(error)}</AlertDescription>
    </Alert>
  )
}

/** Shows what a form needs once it is loaded, and the API's reason when it can't be. */
export function Loaded<TData>({
  query,
  children,
}: {
  query: UseQueryResult<TData>
  children: (data: TData) => ReactNode
}) {
  if (query.data !== undefined) return children(query.data)
  if (query.isError) return <FormError error={query.error} />
  return <Skeleton className="h-24 w-full" />
}

export function Fact({
  label,
  children,
}: {
  label: string
  children: ReactNode
}) {
  return (
    <div>
      <dt className="text-xs text-muted-foreground">{label}</dt>
      <dd className="whitespace-pre-wrap">{children}</dd>
    </div>
  )
}

export function TextField({
  label,
  hint,
  required,
  error,
  value,
  onChange,
}: {
  label: string
  hint?: string
  required?: boolean
  error?: string
  value: string
  onChange: (value: string) => void
}) {
  const id = useId()
  return (
    <Labelled label={label} htmlFor={id} hint={hint} error={error}>
      <Textarea
        id={id}
        required={required}
        value={value}
        onChange={(event) => {
          const typed = event.target.value
          const isBlank = required && typed !== "" && !typed.trim()
          event.target.setCustomValidity(isBlank ? "blank" : "")
          onChange(typed)
        }}
      />
    </Labelled>
  )
}

/** Yes or no, with the reason that a no always needs. */
export function DecisionFooter({
  accept,
  reject = "Từ chối",
  reason,
  isPending,
  cannotAccept = false,
  onDecide,
}: {
  accept: string
  reject?: string
  reason: string
  isPending: boolean
  cannotAccept?: boolean
  onDecide: (isAccepted: boolean) => void
}) {
  return (
    <DialogFooter>
      <Button
        variant="outline"
        disabled={isPending || !reason.trim()}
        onClick={() => onDecide(false)}
      >
        {reject}
      </Button>
      <Button
        disabled={isPending || cannotAccept}
        onClick={() => onDecide(true)}
      >
        {accept}
      </Button>
    </DialogFooter>
  )
}
