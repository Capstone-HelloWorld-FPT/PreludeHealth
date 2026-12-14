import { useState } from "react"
import { Trash2Icon } from "lucide-react"

import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"

import { discardDraft } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"

export function DiscardDraftButton({
  revisionId,
  documentNumber,
}: {
  revisionId: number
  documentNumber: string
}) {
  const [open, setOpen] = useState(false)
  const discard = useManagementMutation({
    mutationFn: () => discardDraft(revisionId),
    success: "Draft discarded",
  })

  return (
    <AlertDialog
      open={open}
      onOpenChange={(next) => {
        if (!discard.isPending) setOpen(next)
      }}
    >
      <AlertDialogTrigger render={<Button variant="action" size="icon-sm" />}>
        <span className="sr-only">Discard the draft of {documentNumber}</span>
        <Trash2Icon aria-hidden />
      </AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            Discard the draft of {documentNumber}?
          </AlertDialogTitle>
          <AlertDialogDescription>
            Everyone&apos;s edits and approvals in it are set aside, and the PDF
            has to be extracted again in Prelude Studio.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel disabled={discard.isPending}>
            Cancel
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={discard.isPending}
            onClick={() =>
              discard.mutate(undefined, { onSuccess: () => setOpen(false) })
            }
          >
            {discard.isPending ? "Discarding…" : "Discard draft"}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
