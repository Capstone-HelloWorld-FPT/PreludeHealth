import { GuidelinePdfLink } from "@/components/guideline-pdf-link"
import {
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceLine,
  TraceTitle,
} from "@/components/ui/trace"

import type { Passage } from "../types"
import { Prose } from "./prose"

/** The end of its path, which tells passages of one disease apart. */
export const sectionOf = ({ heading }: Passage) => heading.split(" > ").at(-1)

/** A cited passage, word for word once opened. */
export function Source({
  id,
  number,
  passage,
  open,
  onOpenChange,
}: {
  id: string
  number: number
  passage: Passage
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  return (
    <li id={id} className="scroll-mt-4 rounded-2xl border px-3 py-2">
      <TraceCollapsible open={open} onOpenChange={onOpenChange}>
        <div className="flex items-center justify-between gap-3">
          <TraceCollapsibleTrigger>
            <TraceLine className="text-foreground">
              <TraceTitle>
                {number}. {sectionOf(passage)}
              </TraceTitle>
            </TraceLine>
          </TraceCollapsibleTrigger>
          <PdfLink passage={passage} />
        </div>
        <p className="text-xs text-muted-foreground">
          {passage.document_number} · {passage.heading}
        </p>
        <TraceCollapsibleContent className="text-foreground">
          <Prose>{passage.content}</Prose>
        </TraceCollapsibleContent>
      </TraceCollapsible>
    </li>
  )
}

export function PdfLink({ passage }: { passage: Passage }) {
  const { file_id, first_page, last_page } = passage

  return (
    <GuidelinePdfLink
      fileId={file_id}
      page={first_page}
      className="shrink-0 text-xs text-primary"
    >
      PDF,{" "}
      {first_page === last_page
        ? `trang ${first_page}`
        : `trang ${first_page}–${last_page}`}
    </GuidelinePdfLink>
  )
}
