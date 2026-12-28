import type { ReactNode } from "react"
import { ExternalLinkIcon } from "lucide-react"
import { toast } from "sonner"

import { apiError, authFetch } from "@/features/auth"
import { cn } from "@/lib/utils"

/** Opens a guideline's PDF at a page, in a new tab. Not a plain link, since only `authFetch` can send the token. */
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
      onClick={() => void openPdf(fileId, page)}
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

async function openPdf(fileId: number, page: number) {
  // Opened before the download: browsers block tabs that open long after the click.
  const tab = window.open("", "_blank")
  try {
    const response = await authFetch(`/api/guideline-files/${fileId}`)
    if (!response.ok) throw await apiError(response)
    const url = URL.createObjectURL(await response.blob())
    if (tab) tab.location.href = `${url}#page=${page}`
    // The tab has its own copy by then, and the PDF may be 64 MB.
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
  } catch (error) {
    tab?.close()
    toast.error(
      error instanceof Error ? error.message : "The PDF could not be opened."
    )
  }
}
