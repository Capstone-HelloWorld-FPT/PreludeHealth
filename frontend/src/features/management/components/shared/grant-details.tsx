import { Badge } from "@/components/ui/badge"

import { formatDateTime } from "./format"
import type { PermissionContext } from "../../types"

export function EffectBadge({ allowed }: { allowed: boolean }) {
  return allowed ? (
    <Badge variant="secondary" className="bg-spark-wash text-spark">
      Allow
    </Badge>
  ) : (
    <Badge variant="destructive">Deny</Badge>
  )
}

/** Scope and expiry of a grant, membership, or inheritance link. */
export function GrantScope({
  context,
  expiresAt,
}: {
  context: PermissionContext
  expiresAt: string | null
}) {
  const entries = Object.entries(context)
  if (entries.length === 0 && !expiresAt) return null

  return (
    <div className="flex flex-wrap items-center gap-1.5 text-xs text-muted-foreground">
      {entries.map(([key, value]) => (
        <Badge key={key} variant="outline" className="font-mono font-normal">
          {key}={value}
        </Badge>
      ))}
      {expiresAt && <span>Expires {formatDateTime(new Date(expiresAt))}</span>}
    </div>
  )
}
