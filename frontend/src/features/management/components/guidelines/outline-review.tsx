import { useQuery } from "@tanstack/react-query"
import { ChevronRightIcon } from "lucide-react"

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

/** How the text is divided: each disease or technique, and the passages search will find in it. */
export function OutlineReview({ revisionId }: { revisionId: number }) {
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

  const { missing_pages, page_count, chunks } = outline.data
  const tops = topSections(outline.data)
  const articles = tops.filter(({ section }) => section.kind === "article")
  const suspects = articles.filter(({ repeated }) => repeated)

  return (
    <section className="space-y-3">
      <h3 className="font-semibold">
        {count(articles.length, "title")}
        <span className="font-normal text-muted-foreground">
          {" "}
          · {count(chunks.length, "passage")}
        </span>
      </h3>

      {missing_pages > 0 && (
        <Alert>
          <AlertDescription>
            {missing_pages} of the PDF&apos;s {page_count} pages were never
            extracted. Search won&apos;t find what is on them.
          </AlertDescription>
        </Alert>
      )}

      {suspects.length > 0 && (
        <Alert variant="destructive">
          <AlertDescription>
            {count(suspects.length, "title")} below{" "}
            {suspects.length === 1 ? "has" : "have"} the same section twice, so
            the next disease or technique was probably taken for part of it. In
            Prelude Studio, find where it starts and set its title to level 1.
          </AlertDescription>
        </Alert>
      )}

      <ul className="divide-y rounded-2xl border">
        {tops.map(({ section, passages, repeated }, index) => (
          <li key={index}>
            {section.kind === "front_matter" ? (
              <p className="flex justify-between gap-3 px-4 py-3 text-sm text-muted-foreground">
                Text before the first title, not searched
                <span>{pages(section.first_page, section.last_page)}</span>
              </p>
            ) : (
              <Article
                section={section}
                passages={passages}
                repeated={repeated}
              />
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
  repeated,
}: {
  section: OutlineSection
  passages: Array<OutlineChunk>
  repeated: string | null
}) {
  return (
    <details className="group">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-4 py-3 text-sm hover:bg-muted/50 [&::-webkit-details-marker]:hidden">
        <ChevronRightIcon
          aria-hidden
          className="size-4 shrink-0 text-muted-foreground transition-transform group-open:rotate-90"
        />
        <span className="min-w-0 flex-1 font-medium">{section.title}</span>
        {repeated && <Badge variant="destructive">“{repeated}” twice</Badge>}
        {passages.length === 0 && <Badge variant="destructive">No text</Badge>}
        <span className="shrink-0 text-muted-foreground">
          {count(passages.length, "passage")} ·{" "}
          {pages(section.first_page, section.last_page)}
        </span>
      </summary>
      <ol className="space-y-3 px-4 pb-4">
        {passages.map((passage, index) => (
          <li key={index} className="rounded-xl bg-muted/50 p-3 text-sm">
            <p className="mb-2 flex justify-between gap-3 text-xs text-muted-foreground">
              <span>{passage.heading}</span>
              <span className="shrink-0">
                {pages(passage.first_page, passage.last_page)}
              </span>
            </p>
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
            repeated: repeatedTitle(sections, index),
          },
        ]
      : []
  )
}

/** A title two main sections of an article share: no disease has "II. CHẨN ĐOÁN" twice. */
function repeatedTitle(sections: Array<OutlineSection>, article: number) {
  const titles = sections
    .filter(({ parent, level }) => parent === article && level === 2)
    .map(({ title }) => title.toLowerCase())
  const repeated = titles.findIndex(
    (title, index) => titles.indexOf(title) !== index
  )
  return repeated < 0
    ? null
    : sections.filter(({ parent, level }) => parent === article && level === 2)[
        repeated
      ].title
}
