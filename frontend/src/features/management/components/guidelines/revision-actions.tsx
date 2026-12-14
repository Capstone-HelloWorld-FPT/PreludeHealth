import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Spinner } from "@/components/ui/spinner"
import { Textarea } from "@/components/ui/textarea"

import {
  approveRevision,
  archiveRevision,
  managementQueries,
  publishRevision,
  reopenRevision,
  requestRevisionChanges,
} from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { ConfirmDialog } from "./confirm-dialog"
import { count } from "./labels"
import type { GuidelineRevision } from "../../types"

type Step = "approve" | "reopen" | "publish" | "archive"

const STEPS: Record<
  Step,
  {
    run: (revisionId: number) => Promise<void>
    title: string
    description: string
    action: string
    success: string
    destructive?: boolean
  }
> = {
  approve: {
    run: approveRevision,
    title: "Approve this version?",
    description:
      "The text and search chunks will be locked as shown below. You can still reopen it before publishing.",
    action: "Approve",
    success: "Version approved",
  },
  reopen: {
    run: reopenRevision,
    title: "Return to Prelude Studio?",
    description:
      "The locked chunks will be cleared so editors can modify the draft in Prelude Studio again.",
    action: "Return to Studio",
    success: "Returned to draft",
  },
  publish: {
    run: publishRevision,
    title: "Publish this version?",
    description:
      "Questions will be answered from it. It replaces the currently published version, if there is one.",
    action: "Publish",
    success: "Publishing started",
  },
  archive: {
    run: archiveRevision,
    title: "Withdraw this version?",
    description:
      "Questions will no longer be answered from this guideline. You can publish it again later.",
    action: "Withdraw",
    success: "Withdrawn from search",
    destructive: true,
  },
}

/** Review & publishing action bar for a revision (data editing happens in Prelude Studio). */
export function RevisionActions({
  revision,
  documentNumber,
}: {
  revision: GuidelineRevision
  documentNumber: string
}) {
  const [step, setStep] = useState<Step | null>(null)
  const [shown, setShown] = useState<Step>("approve")
  const [changeDialogOpen, setChangeDialogOpen] = useState(false)
  const [reviewNote, setReviewNote] = useState("")

  const outline = useQuery(managementQueries.outline(revision.id))
  const mutation = useManagementMutation({
    mutationFn: () => STEPS[shown].run(revision.id),
    success: STEPS[shown].success,
  })
  const requestChanges = useManagementMutation({
    mutationFn: (note: string) => requestRevisionChanges(revision.id, note),
    success: "Returned to Prelude Studio with feedback",
  })

  const button = (
    name: Step,
    variant: "default" | "outline" | "ghost" = "default",
    disabled = false
  ) => (
    <Button
      variant={variant}
      disabled={disabled}
      onClick={() => {
        setShown(name)
        setStep(name)
      }}
    >
      {STEPS[name].action}
    </Button>
  )

  return (
    <section className="space-y-3 rounded-2xl border p-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm">
          <Progress revision={revision} documentNumber={documentNumber} />
        </p>
        {!revision.publishing && (
          <div className="flex flex-wrap gap-2">
            {revision.status === "in_review" && (
              <>
                <Button
                  variant="outline"
                  onClick={() => setChangeDialogOpen(true)}
                >
                  Request changes
                </Button>
                {button(
                  "approve",
                  "default",
                  !outline.data || !outline.data.report.can_submit
                )}
              </>
            )}
            {revision.status === "approved" && button("reopen", "outline")}
            {(revision.status === "approved" ||
              revision.status === "archived") &&
              button("publish")}
            {revision.status === "published" && button("archive", "outline")}
          </div>
        )}
      </div>

      {revision.review_note && revision.status === "draft" && (
        <Alert>
          <AlertDescription>
            Last change request
            {revision.review_requested_by
              ? ` by ${revision.review_requested_by}`
              : ""}
            : {revision.review_note}
          </AlertDescription>
        </Alert>
      )}

      {revision.publish_error && (
        <Alert variant="destructive">
          <AlertDescription>
            Publishing failed: {revision.publish_error}
          </AlertDescription>
        </Alert>
      )}

      <ConfirmDialog
        open={step !== null}
        onOpenChange={(open) => {
          if (!open) setStep(null)
        }}
        {...STEPS[shown]}
        pending={mutation.isPending}
        onConfirm={() =>
          mutation.mutate(undefined, { onSettled: () => setStep(null) })
        }
      />

      <Dialog open={changeDialogOpen} onOpenChange={setChangeDialogOpen}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Request changes</DialogTitle>
            <DialogDescription>
              Explain what needs to be fixed (page numbers, broken tables,
              headings). This note will appear directly in Prelude Studio.
            </DialogDescription>
          </DialogHeader>
          <Textarea
            value={reviewNote}
            onChange={(event) => setReviewNote(event.target.value)}
            placeholder="e.g. Page 14 table is missing its header; section II on page 22 needs a level 1 heading."
            rows={4}
          />
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setChangeDialogOpen(false)}
              disabled={requestChanges.isPending}
            >
              Cancel
            </Button>
            <Button
              variant="destructive"
              disabled={
                requestChanges.isPending || reviewNote.trim().length < 5
              }
              onClick={() =>
                requestChanges.mutate(reviewNote.trim(), {
                  onSuccess: () => {
                    setReviewNote("")
                    setChangeDialogOpen(false)
                  },
                })
              }
            >
              Send back to Studio
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}

function Progress({
  revision,
  documentNumber,
}: {
  revision: GuidelineRevision
  documentNumber: string
}) {
  if (revision.publishing) {
    return (
      <span className="flex items-center gap-2" role="status">
        <Spinner aria-hidden />
        Publishing… {revision.embedded_chunks} of{" "}
        {count(revision.chunks, "passage")} ready
      </span>
    )
  }
  if (revision.status === "draft") {
    return `Being edited in Prelude Studio (${documentNumber}). Editors will submit it here once ready.`
  }
  if (revision.status === "in_review") {
    const by = revision.submitted_by ? ` by ${revision.submitted_by}` : ""
    return `Submitted${by} for clinical approval. Inspect the QA report and passages below.`
  }
  if (revision.status === "approved") {
    const by = revision.approved_by ? ` by ${revision.approved_by}` : ""
    return `Approved${by}. Publish it to make it searchable.`
  }
  if (revision.status === "published") {
    return `Questions are answered from this version (${count(revision.chunks, "passage")}).`
  }
  return "Not in search any more. You can go back to it by publishing it again."
}
