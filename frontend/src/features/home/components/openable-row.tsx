import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"

import type { Step } from "../steps"
import { MiniSteps } from "./mini-steps"

export function OpenableRow({
  openLabel,
  steps,
  due,
  isOverdue,
  onOpen,
  children,
}: {
  openLabel: string
  steps: Array<Step>
  due: string | null
  isOverdue: boolean
  onOpen: () => void
  children: ReactNode
}) {
  return (
    <div className="relative flex flex-col gap-3 rounded-lg px-3 py-3 text-sm hover:bg-muted/50 sm:flex-row sm:items-start">
      <div className="min-w-0 flex-1 space-y-1">{children}</div>
      <div className="flex flex-col items-start gap-2 sm:w-52 sm:shrink-0 sm:items-end">
        <MiniSteps steps={steps} due={due} isOverdue={isOverdue} />
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="h-9 after:absolute after:inset-0 after:rounded-lg active:not-aria-[haspopup]:translate-none sm:h-7"
          aria-label={openLabel}
          onClick={onOpen}
        >
          Xem chi tiết
        </Button>
      </div>
    </div>
  )
}
