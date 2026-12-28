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
    title: "Duyệt bản sửa đổi này?",
    description:
      "Nội dung và các đoạn tra cứu sẽ được khóa như bên dưới. Bạn vẫn có thể mở lại trước khi ban hành.",
    action: "Duyệt",
    success: "Đã duyệt bản sửa đổi",
  },
  reopen: {
    run: reopenRevision,
    title: "Trả về Prelude Studio?",
    description:
      "Các đoạn đã khóa sẽ bị xóa để người biên tập tiếp tục sửa bản nháp trong Prelude Studio.",
    action: "Trả về Studio",
    success: "Đã trả về bản nháp",
  },
  publish: {
    run: publishRevision,
    title: "Ban hành bản sửa đổi này?",
    description:
      "Các câu hỏi sẽ được trả lời từ phiên bản này và thay thế phiên bản đang ban hành (nếu có).",
    action: "Ban hành",
    success: "Đã bắt đầu ban hành",
  },
  archive: {
    run: archiveRevision,
    title: "Gỡ bản sửa đổi này?",
    description:
      "Các câu hỏi sẽ không còn dùng hướng dẫn chuyên môn này. Bạn có thể ban hành lại sau.",
    action: "Gỡ",
    success: "Đã gỡ khỏi tra cứu",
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
    success: "Đã trả về Prelude Studio kèm nhận xét",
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
                  Yêu cầu chỉnh sửa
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
            Yêu cầu chỉnh sửa gần nhất
            {revision.review_requested_by
              ? ` của ${revision.review_requested_by}`
              : ""}
            : {revision.review_note}
          </AlertDescription>
        </Alert>
      )}

      {revision.publish_error && (
        <Alert variant="destructive">
          <AlertDescription>
            Ban hành thất bại: {revision.publish_error}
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
            <DialogTitle>Yêu cầu chỉnh sửa</DialogTitle>
            <DialogDescription>
              Nêu rõ những điểm cần sửa (số trang, bảng lỗi, tiêu đề). Ghi chú
              này sẽ hiển thị trực tiếp trong Prelude Studio.
            </DialogDescription>
          </DialogHeader>
          <Textarea
            value={reviewNote}
            onChange={(event) => setReviewNote(event.target.value)}
            placeholder="Ví dụ: Bảng trang 14 thiếu dòng tiêu đề; mục II trang 22 cần tiêu đề cấp 1."
            rows={4}
          />
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setChangeDialogOpen(false)}
              disabled={requestChanges.isPending}
            >
              Hủy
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
              Gửi lại Studio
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
        Đang ban hành… {revision.embedded_chunks}/
        {count(revision.chunks, "đoạn")} sẵn sàng
      </span>
    )
  }
  if (revision.status === "draft") {
    return `Đang soạn trong Prelude Studio (${documentNumber}). Người biên tập sẽ gửi lên đây khi sẵn sàng.`
  }
  if (revision.status === "in_review") {
    const by = revision.submitted_by ? ` (${revision.submitted_by})` : ""
    return `Đã gửi duyệt chuyên môn${by}. Kiểm tra báo cáo chất lượng và các đoạn bên dưới.`
  }
  if (revision.status === "approved") {
    const by = revision.approved_by ? ` (${revision.approved_by})` : ""
    return `Đã duyệt${by}. Ban hành để đưa vào tra cứu.`
  }
  if (revision.status === "published") {
    return `Các câu hỏi đang được trả lời từ phiên bản này (${count(revision.chunks, "đoạn")}).`
  }
  return "Không còn trong tra cứu. Bạn có thể ban hành lại nếu cần dùng."
}
