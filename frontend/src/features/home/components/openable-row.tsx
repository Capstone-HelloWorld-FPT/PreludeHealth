import type { ReactNode } from "react"
import { ChevronRightIcon } from "lucide-react"

export function OpenableRow({
  onOpen,
  children,
}: {
  onOpen: () => void
  children: ReactNode
}) {
  return (
    <button
      type="button"
      className="w-full space-y-1 rounded-lg px-3 py-3 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
      onClick={onOpen}
    >
      {children}
      <span className="flex items-center gap-1 font-medium underline underline-offset-4">
        Xem chi tiết
        <ChevronRightIcon aria-hidden className="size-4" />
      </span>
    </button>
  )
}
