import { useEffect, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ArrowLeftIcon, ChevronLeftIcon, ChevronRightIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Spinner } from "@/components/ui/spinner"

import { managementQueries } from "../../api/management"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { PageMarkdown } from "./page-markdown"

/** The PDF on the left and the text read from the same page on the right. */
export function DocumentReviewPage({
  documentId,
  page: requested,
  onPageChange,
}: {
  documentId: number
  page: number
  onPageChange: (page: number) => void
}) {
  const document = useQuery(managementQueries.document(documentId))
  const pages = useQuery(managementQueries.documentPages(documentId))

  if (document.isPending || pages.isPending) return <TableSkeleton />

  if (document.isError || pages.isError) {
    return (
      <QueryError
        error={document.error ?? pages.error}
        forbidden="Your account isn't allowed to view documents."
        fallback="Couldn't load this document."
      />
    )
  }

  const last = document.data.page_count
  const page = Math.min(requested, last)
  const text = pages.data.find((item) => item.page === page)

  return (
    <div className="flex h-svh flex-col">
      <header className="flex flex-wrap items-center gap-3 border-b px-4 py-2">
        <Link
          to="/management/documents"
          search={{ document: documentId }}
          className="inline-flex min-w-0 flex-1 items-center gap-1 text-sm text-muted-foreground hover:text-foreground"
        >
          <ArrowLeftIcon aria-hidden className="size-4 shrink-0" />
          <span className="truncate">{document.data.original_name}</span>
        </Link>
        <div className="flex items-center gap-2 text-sm">
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Previous page"
            disabled={page <= 1}
            onClick={() => onPageChange(page - 1)}
          >
            <ChevronLeftIcon aria-hidden />
          </Button>
          <Input
            // Starts over when the page changes some other way...
            key={page}
            type="number"
            aria-label="Page"
            className="h-7 w-18 text-center"
            min={1}
            max={last}
            defaultValue={page}
            onKeyDown={(event) => {
              if (event.key === "Enter") event.currentTarget.blur()
            }}
            onBlur={(event) => {
              const next = Math.trunc(event.target.valueAsNumber)
              if (next >= 1 && next <= last) onPageChange(next)
              else event.target.value = String(page)
            }}
          />
          <span className="text-muted-foreground">of {last}</span>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Next page"
            disabled={page >= last}
            onClick={() => onPageChange(page + 1)}
          >
            <ChevronRightIcon aria-hidden />
          </Button>
        </div>
      </header>

      <div className="grid min-h-0 flex-1 grid-rows-2 lg:grid-cols-2 lg:grid-rows-1">
        <PdfPane documentId={documentId} page={page} />
        <section
          // Every page starts at its top...
          key={page}
          aria-label="Markdown"
          className="overflow-y-auto border-t bg-background p-6 lg:border-t-0 lg:border-l"
        >
          {text ? (
            <PageMarkdown>{text.markdown}</PageMarkdown>
          ) : (
            <p className="text-sm text-muted-foreground">
              This page hasn&apos;t been read yet.
            </p>
          )}
        </section>
      </div>
    </div>
  )
}

function PdfPane({ documentId, page }: { documentId: number; page: number }) {
  const file = useQuery(managementQueries.documentFile(documentId))
  const [url, setUrl] = useState<string | null>(null)
  const blob = file.data

  // The browser's own viewer can't send the access token, so it gets the downloaded copy...
  useEffect(() => {
    if (!blob) return
    const objectUrl = URL.createObjectURL(blob)
    setUrl(objectUrl)
    return () => URL.revokeObjectURL(objectUrl)
  }, [blob])

  if (file.isError) {
    return (
      <QueryError
        error={file.error}
        forbidden="Your account isn't allowed to open this PDF."
        fallback="Couldn't load the PDF."
      />
    )
  }
  if (!url) {
    return (
      <div className="flex items-center justify-center">
        <Spinner aria-label="Loading the PDF" />
      </div>
    )
  }
  return (
    <iframe
      // The viewer only reads the page number when it opens...
      key={page}
      title="PDF"
      src={`${url}#page=${page}&view=FitH&navpanes=0`}
      className="size-full"
    />
  )
}
