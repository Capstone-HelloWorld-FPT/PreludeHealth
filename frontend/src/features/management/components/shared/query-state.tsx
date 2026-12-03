import { CircleAlertIcon } from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Skeleton } from "@/components/ui/skeleton"
import { ApiError } from "@/features/auth"

export function TableSkeleton({ rows = 8 }: { rows?: number }) {
  return (
    <div className="space-y-2 p-4" aria-hidden>
      {Array.from({ length: rows }, (_, index) => (
        <Skeleton key={index} className="h-10 w-full" />
      ))}
    </div>
  )
}

export function QueryError({
  error,
  forbidden,
  fallback,
}: {
  error: unknown
  /** Shown when the account lacks the permission the page needs. */
  forbidden: string
  fallback: string
}) {
  return (
    <div className="p-4">
      <Alert variant="destructive">
        <CircleAlertIcon aria-hidden />
        <AlertDescription>
          {error instanceof ApiError && error.status === 403
            ? forbidden
            : fallback}
        </AlertDescription>
      </Alert>
    </div>
  )
}
