import { ApiError } from "../api/client"

/** The first field's message, or else the whole answer's. */
export function problemOf(error: unknown) {
  if (!error) return null
  if (!(error instanceof ApiError)) {
    return "Hiện chưa thực hiện được. Bạn thử lại sau."
  }
  return Object.values(error.errors ?? {})[0]?.[0] ?? error.message
}

export function FormProblem({ children }: { children: string | null }) {
  if (!children) return null
  return (
    <p
      role="alert"
      className="rounded-lg bg-destructive/10 px-3 py-2 text-sm text-destructive"
    >
      {children}
    </p>
  )
}
