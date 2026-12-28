import { ExternalLinkIcon } from "lucide-react"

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
    <a
      href={`/api/guideline-files/${file_id}#page=${first_page}`}
      target="_blank"
      rel="noreferrer"
      className="flex shrink-0 items-center gap-1 text-xs text-primary hover:underline"
    >
      PDF,{" "}
      {first_page === last_page
        ? `page ${first_page}`
        : `pages ${first_page}–${last_page}`}
      <ExternalLinkIcon aria-hidden className="size-3" />
    </a>
  )
}
