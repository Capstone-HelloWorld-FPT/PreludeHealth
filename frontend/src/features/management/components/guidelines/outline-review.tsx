import { useQuery } from "@tanstack/react-query"
import { ChevronRightIcon, ExternalLinkIcon } from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"

import { managementQueries } from "../../api/management"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { count, pages } from "./labels"
import type {
  GuidelineOutline,
  OutlineChunk,
  OutlineSection,
} from "../../types"

/** Review packet: deterministic QA gates, outline tree, and actual RAG passages with PDF page links. */
export function OutlineReview({
  revisionId,
  fileId,
}: {
  revisionId: number
  fileId: number
}) {
  const outline = useQuery(managementQueries.outline(revisionId))

  if (outline.isPending) return <TableSkeleton rows={5} />

  if (outline.isError) {
    return (
      <QueryError
        error={outline.error}
        forbidden="Your account isn't allowed to view guidelines."
        fallback="Couldn't load this version's content. Try reloading the page."
      />
    )
  }

  const { chunks, report } = outline.data
  const tops = topSections(outline.data)
  const articles = tops.filter(
    ({ section }) => section.kind === "article" || section.kind === "appendix"
  )
  const coverage = Math.round(report.stats.coverage_ratio * 100)

  return (
    <section className="space-y-3">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h3 className="font-semibold">
          {count(articles.length, "title")}
          <span className="font-normal text-muted-foreground">
            {" "}
            · {count(chunks.length, "passage")}
          </span>
        </h3>
        <p className="text-xs text-muted-foreground tabular-nums">
          Coverage {coverage}% · Stitched {report.stats.stitched_paragraphs}{" "}
          sentences &amp; {report.stats.stitched_tables} tables across pages
        </p>
      </div>

      {report.blocking_errors.length > 0 && (
        <Alert variant="destructive">
          <AlertDescription>
            <p className="mb-1 font-medium">
              Blocking QA issues ({report.blocking_errors.length})
            </p>
            <ul className="list-disc space-y-1 pl-4">
              {report.blocking_errors.map((issue, index) => (
                <li key={index}>{issue.message}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      {report.warnings.length > 0 && (
        <Alert>
          <AlertDescription>
            <p className="mb-1 font-medium">
              QA warnings ({report.warnings.length})
            </p>
            <ul className="list-disc space-y-1 pl-4">
              {report.warnings.map((issue, index) => (
                <li key={index}>{issue.message}</li>
              ))}
            </ul>
          </AlertDescription>
        </Alert>
      )}

      <ul className="divide-y rounded-2xl border">
        {tops.map(({ section, passages }, index) => (
          <li key={index}>
            {section.kind === "front_matter" ? (
              <p className="flex justify-between gap-3 px-4 py-3 text-sm text-muted-foreground">
                Text before the first title, not searched
                <span>{pages(section.first_page, section.last_page)}</span>
              </p>
            ) : section.kind === "references" ? (
              <p className="flex justify-between gap-3 px-4 py-3 text-sm text-muted-foreground">
                {section.title} (references, excluded from search)
                <span>{pages(section.first_page, section.last_page)}</span>
              </p>
            ) : (
              <Article section={section} passages={passages} fileId={fileId} />
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}

function Article({
  section,
  passages,
  fileId,
}: {
  section: OutlineSection
  passages: Array<OutlineChunk>
  fileId: number
}) {
  return (
    <details className="group">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-4 py-3 text-sm hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
        <ChevronRightIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90"
        />
        <span className="min-w-0 flex-1 font-medium">{section.title}</span>
        {section.kind === "appendix" && (
          <Badge variant="outline">Appendix</Badge>
        )}
        {passages.length === 0 && <Badge variant="destructive">No text</Badge>}
        <span className="shrink-0 text-muted-foreground">
          {count(passages.length, "passage")} ·{" "}
          {pages(section.first_page, section.last_page)}
        </span>
      </summary>
      <ol className="space-y-3 px-4 pb-4">
        {passages.map((passage, index) => (
          <li key={index} className="rounded-xl bg-muted/50 p-3 text-sm">
            <div className="mb-2 flex items-center justify-between gap-3 text-xs text-muted-foreground">
              <span>{passage.heading}</span>
              <span className="flex shrink-0 items-center gap-2">
                <span>{pages(passage.first_page, passage.last_page)}</span>
                <a
                  href={`/api/guideline-files/${fileId}#page=${passage.first_page}`}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1 underline-offset-4 hover:text-foreground hover:underline"
                >
                  PDF
                  <ExternalLinkIcon aria-hidden className="size-3" />
                </a>
              </span>
            </div>
            <p className="break-words whitespace-pre-wrap">{passage.content}</p>
          </li>
        ))}
      </ol>
    </details>
  )
}

/** The outline's top level, each with the passages of everything under it. */
function topSections({ sections, chunks }: GuidelineOutline) {
  const topOf = (index: number): number => {
    const { parent } = sections[index]
    return parent === null ? index : topOf(parent)
  }
  const passages = new Map<number, Array<OutlineChunk>>()
  for (const chunk of chunks) {
    const top = topOf(chunk.section)
    passages.set(top, [...(passages.get(top) ?? []), chunk])
  }
  return sections.flatMap((section, index) =>
    section.parent === null
      ? [
          {
            section,
            passages: passages.get(index) ?? [],
          },
        ]
      : []
  )
}
