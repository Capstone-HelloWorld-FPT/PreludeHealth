function extractErrorMessage(error: unknown): string | null {
  if (typeof error === "string") return error
  if (
    error &&
    typeof error === "object" &&
    "message" in error &&
    typeof error.message === "string"
  ) {
    return error.message
  }
  return null
}

export function FieldError({
  errors,
  serverError,
}: {
  errors: Array<unknown>
  serverError?: string
}) {
  const clientMessage = errors.map(extractErrorMessage).find(Boolean)
  const message = clientMessage ?? serverError

  if (!message) return null

  return (
    <p role="alert" className="text-xs text-destructive">
      {message}
    </p>
  )
}
