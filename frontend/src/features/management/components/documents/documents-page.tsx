import { useRef } from "react"
import { useQuery } from "@tanstack/react-query"
import { UploadIcon } from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

import { managementQueries, uploadDocument } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { DataTable } from "../data-table/data-table"
import { errorMessage } from "../shared/format"
import { QueryError, TableSkeleton } from "../shared/query-state"
import { documentColumns } from "./document-columns"
import { DocumentSheet } from "./document-sheet"
import { STATUS_LABELS } from "./labels"
import type { DataTableView } from "../data-table/data-table"
import type { PdfDocument } from "../../types"

const VIEWS: Array<DataTableView> = [
  { id: "all", label: "All", columnFilters: [] },
  ...Object.entries(STATUS_LABELS).map(([status, label]) => ({
    id: status,
    label,
    columnFilters: [{ id: "status", value: status }],
  })),
]

const getDocumentId = (document: PdfDocument) => String(document.id)

export function DocumentsPage({
  openId,
  onOpenChange,
}: {
  /** The PDF whose sheet is open. */
  openId: number | undefined
  onOpenChange: (id: number | undefined) => void
}) {
  const documents = useQuery(managementQueries.documents())
  const input = useRef<HTMLInputElement>(null)
  const upload = useManagementMutation({
    mutationFn: uploadDocument,
    success: "PDF uploaded",
  })

  if (documents.isPending) return <TableSkeleton />

  if (documents.isError) {
    return (
      <QueryError
        error={documents.error}
        forbidden="Your account isn't allowed to view documents."
        fallback="Couldn't load documents. Try reloading the page."
      />
    )
  }

  return (
    <>
      {upload.isError && (
        <div className="border-b p-3">
          <Alert variant="destructive">
            <AlertDescription>{errorMessage(upload.error)}</AlertDescription>
          </Alert>
        </div>
      )}
      <input
        ref={input}
        type="file"
        accept="application/pdf,.pdf"
        aria-label="PDF file"
        className="hidden"
        onChange={(event) => {
          const file = event.target.files?.[0]
          // Clear it so choosing the same file again still fires a change...
          event.target.value = ""
          if (file) {
            upload.mutate(file, { onSuccess: ({ id }) => onOpenChange(id) })
          }
        }}
      />
      <DataTable
        columns={documentColumns}
        data={documents.data}
        getRowId={getDocumentId}
        views={VIEWS}
        searchPlaceholder="Search by file name"
        emptyMessage={
          documents.data.length === 0
            ? "No documents yet. Upload a PDF of up to 64 MB."
            : "No matching documents."
        }
        toolbar={() => (
          <Button
            size="sm"
            disabled={upload.isPending}
            onClick={() => input.current?.click()}
          >
            {upload.isPending ? (
              <Spinner aria-hidden />
            ) : (
              <UploadIcon aria-hidden />
            )}
            {upload.isPending ? "Uploading…" : "Upload PDF"}
          </Button>
        )}
      />
      <DocumentSheet
        document={documents.data.find(({ id }) => id === openId)}
        onClose={() => onOpenChange(undefined)}
      />
    </>
  )
}
