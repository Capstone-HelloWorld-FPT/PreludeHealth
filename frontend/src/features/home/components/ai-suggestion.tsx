import { SparklesIcon } from "lucide-react"

import { Badge } from "@/components/ui/badge"

import type { DroppedSuggestion } from "../types"

const droppedReasons: Record<DroppedSuggestion["reason"], string> = {
  not_offered: "không có trong danh sách gửi cho AI",
  repeated: "AI nêu nhiều lần",
  no_citation: "không có trích dẫn khớp",
  too_many: "vượt quá 30 bài của một bản nháp",
}

export function AiSuggestion({ reason }: { reason?: string }) {
  return (
    <p className="text-sm">
      <Badge className="bg-accent text-accent-foreground">
        <SparklesIcon aria-hidden data-icon="inline-start" />
        AI gợi ý
      </Badge>
      {reason && <span className="ml-2 text-muted-foreground">{reason}</span>}
    </p>
  )
}

export function DroppedSuggestions({
  list = [],
}: {
  list?: Array<DroppedSuggestion>
}) {
  if (list.length === 0) return null
  return (
    <details className="px-3 text-sm">
      <summary className="min-h-9 cursor-pointer py-2 text-muted-foreground">
        Bài AI nêu nhưng đã bỏ ({list.length})
      </summary>
      <ul className="space-y-1 pb-2">
        {list.map((it) => (
          <li key={`${it.name}:${it.reason}`}>
            <span className="font-medium">{it.name}</span>
            <span className="text-muted-foreground">
              : {droppedReasons[it.reason]}
            </span>
          </li>
        ))}
      </ul>
    </details>
  )
}
