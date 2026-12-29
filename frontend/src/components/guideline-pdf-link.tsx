import type { ReactNode } from "react"
import { ExternalLinkIcon } from "lucide-react"

import { openFile } from "@/lib/open-file"
import { cn } from "@/lib/utils"

/** Opens a guideline's PDF at a page, in a new tab. */
export function GuidelinePdfLink({
  fileId,
  page,
  className,
  children,
}: {
  fileId: number
  page: number
  className?: string
  children: ReactNode
}) {
  return (
    <button
      type="button"
      onClick={() =>
        void openFile(`/api/guideline-files/${fileId}`, `#page=${page}`)
      }
      className={cn(
        "inline-flex cursor-pointer items-center gap-1 hover:underline",
        className
      )}
    >
      {children}
      <ExternalLinkIcon aria-hidden className="size-3" />
    </button>
  )
}
