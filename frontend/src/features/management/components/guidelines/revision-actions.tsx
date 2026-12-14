import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Spinner } from "@/components/ui/spinner"

import {
  approveRevision,
  archiveRevision,
  discardDraft,
  managementQueries,
  publishRevision,
  reopenRevision,
} from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { ConfirmDialog } from "./confirm-dialog"
import { count } from "./labels"
import type { GuidelineOutline, GuidelineRevision } from "../../types"

type Step = "approve" | "discard" | "reopen" | "publish" | "archive"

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
    title: "Finish the review?",
    description:
      "The text is locked as it is shown below. You can reopen it until it is published.",
    action: "Finish review",
    success: "Review finished",
  },
  discard: {
    run: discardDraft,
    title: "Discard this draft?",
    description:
      "Everyone's edits and approvals in it are set aside, and the PDF has to be extracted again in Prelude Studio.",
    action: "Discard draft",
    success: "Draft discarded",
    destructive: true,
  },
  reopen: {
    run: reopenRevision,
    title: "Reopen the review?",
    description: "The text can be corrected in Prelude Studio again.",
    action: "Reopen",
    success: "Review reopened",
  },
  publish: {
    run: publishRevision,
    title: "Publish this version?",
    description:
      "Questions will be answered from it. It takes the place of the version published now, if there is one.",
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

/** Where the version stands, what is left to do, and the next step. */
export function RevisionActions({
  revision,
  documentNumber,
}: {
  revision: GuidelineRevision
  documentNumber: string
}) {
  const [step, setStep] = useState<Step | null>(null)
  // Keeps the dialog's words while it closes.
  const [shown, setShown] = useState<Step>("approve")
  const outline = useQuery(managementQueries.outline(revision.id))
  const mutation = useManagementMutation({
    mutationFn: () => STEPS[shown].run(revision.id),
    success: STEPS[shown].success,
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
          <Progress
            revision={revision}
            outline={outline.data}
            documentNumber={documentNumber}
          />
        </p>
        {!revision.publishing && (
          <div className="flex flex-wrap gap-2">
            {revision.status === "draft" && (
              <>
                {button("discard", "ghost")}
                {button(
                  "approve",
                  "default",
                  !outline.data ||
                    outline.data.pending_blocks > 0 ||
                    outline.data.chunks.length === 0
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
    </section>
  )
}

function Progress({
  revision,
  outline,
  documentNumber,
}: {
  revision: GuidelineRevision
  outline: GuidelineOutline | undefined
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
  if (revision.status === "approved") {
    return `Reviewed by ${revision.approved_by}. Publish it to make it searchable.`
  }
  if (revision.status === "published") {
    return `Questions are answered from this version (${count(revision.chunks, "passage")}).`
  }
  if (revision.status === "archived") {
    return "Not in search any more. You can go back to it by publishing it again."
  }
  if (!outline) return "Loading…"
  if (outline.pending_blocks > 0) {
    return `${count(outline.pending_blocks, "block")} left to approve or skip. Open ${documentNumber} in Prelude Studio.`
  }
  if (outline.chunks.length === 0) {
    return "No disease or technique found. In Prelude Studio, set each one's title to level 1."
  }
  return "Every block is reviewed. Check how the text is divided below, then finish the review."
}
