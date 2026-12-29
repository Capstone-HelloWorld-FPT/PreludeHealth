import { useQuery } from "@tanstack/react-query"
import { KeyRoundIcon, XIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"

import { managementQueries } from "../../api/management"
import { describeNode } from "./format"
import { EffectBadge, GrantScope } from "./grant-details"
import type { PermissionNode } from "../../types"

/** The permission nodes set on a user or a role, each removable on its own. */
export function NodeList({
  nodes,
  empty,
  onRemove,
  removing,
}: {
  nodes: Array<PermissionNode>
  empty: string
  onRemove: (node: PermissionNode) => void
  removing: boolean
}) {
  const { data: catalog } = useQuery(managementQueries.catalog())

  if (nodes.length === 0) {
    return <EmptyState icon={KeyRoundIcon} title={empty} />
  }

  return (
    <ul className="divide-y rounded-xl border">
      {nodes.map((node) => (
        <li key={node.id} className="flex items-start gap-3 px-3 py-2.5">
          <div className="min-w-0 flex-1 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-medium">
                {describeNode(node.node, catalog)}
              </span>
              <EffectBadge allowed={node.allowed} />
            </div>
            <code className="text-xs text-muted-foreground">{node.node}</code>
            <GrantScope context={node.context} expiresAt={node.expires_at} />
          </div>
          <Button
            variant="action"
            size="icon-sm"
            aria-label={`Xóa ${node.node}`}
            disabled={removing}
            onClick={() => onRemove(node)}
          >
            <XIcon aria-hidden />
          </Button>
        </li>
      ))}
    </ul>
  )
}
