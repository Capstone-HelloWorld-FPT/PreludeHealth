import { useState } from "react"
import { MoreHorizontalIcon, PencilIcon, Trash2Icon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"

import { deleteGuideline } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { ConfirmDialog } from "./confirm-dialog"
import { GuidelineDialog } from "./guideline-dialog"
import type { Guideline } from "../../types"

export function GuidelineRowMenu({
  guideline,
  guidelines,
}: {
  guideline: Guideline
  guidelines: Array<Guideline>
}) {
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const remove = useManagementMutation({
    mutationFn: () => deleteGuideline(guideline.id),
    success: `Deleted ${guideline.document_number}`,
  })

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger
          render={<Button variant="action" size="icon-sm" />}
        >
          <span className="sr-only">
            Actions for {guideline.document_number}
          </span>
          <MoreHorizontalIcon aria-hidden />
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onClick={() => setEditing(true)}>
            <PencilIcon aria-hidden />
            Edit
          </DropdownMenuItem>
          {!guideline.draft && !guideline.published && (
            <DropdownMenuItem
              variant="destructive"
              onClick={() => setDeleting(true)}
            >
              <Trash2Icon aria-hidden />
              Delete
            </DropdownMenuItem>
          )}
        </DropdownMenuContent>
      </DropdownMenu>

      {editing && (
        <GuidelineDialog
          guideline={guideline}
          guidelines={guidelines}
          open
          onOpenChange={setEditing}
        />
      )}
      <ConfirmDialog
        open={deleting}
        onOpenChange={setDeleting}
        title={`Delete ${guideline.document_number}?`}
        description="It leaves the library, along with any discarded drafts and their PDF. This can't be undone."
        action="Delete guideline"
        destructive
        pending={remove.isPending}
        onConfirm={() =>
          remove.mutate(undefined, { onSettled: () => setDeleting(false) })
        }
      />
    </>
  )
}
