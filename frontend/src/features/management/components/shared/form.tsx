import { ApiError } from "@/features/auth"

import { errorMessage } from "./format"

/**
 * Runs a submission inside a TanStack Form `onSubmitAsync` validator: the
 * API's 422 field errors land on the matching fields, and any other failure
 * keeps the form open (the mutation already reported it in a toast).
 */
export async function submitErrors(submission: Promise<unknown>) {
  try {
    await submission
    return undefined
  } catch (error) {
    if (error instanceof ApiError && error.errors) {
      const fields = Object.fromEntries(
        Object.entries(error.errors).map(([field, messages]) => [
          field,
          messages[0] ?? "",
        ])
      )
      return { form: error.message, fields }
    }
    return { form: errorMessage(error), fields: {} }
  }
}

export function FormFieldError({ errors }: { errors: Array<unknown> }) {
  const message = errors
    .map((error) =>
      typeof error === "string"
        ? error
        : error && typeof error === "object" && "message" in error
          ? String(error.message)
          : null
    )
    .find(Boolean)

  if (!message) return null

  return (
    <p role="alert" className="text-xs text-destructive">
      {message}
    </p>
  )
}
