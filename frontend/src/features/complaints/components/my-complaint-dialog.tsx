import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Fact, complaintCategoryLabels, formatShortDay } from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintProgress } from "./complaint-progress"

export function MyComplaintDialog({
  complaint,
  onClose,
}: {
  complaint: Complaint
  onClose: () => void
}) {
  const { details, extended_due_on: newDue } = complaint
  const isAnswered = complaint.status === "answered"
  const answer = details?.answer ?? "Phòng khám trả lời bạn bằng thư giấy."

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Khiếu nại của bạn</DialogTitle>
          <DialogDescription>
            Khiếu nại{" "}
            {complaintCategoryLabels[complaint.category].toLowerCase()}, gửi
            ngày {formatShortDay(complaint.received_on)}
          </DialogDescription>
        </DialogHeader>
        <ComplaintProgress complaint={complaint} />
        <dl className="space-y-3">
          <Fact label="Nội dung khiếu nại">{details?.content}</Fact>
          {newDue && (
            <Fact label="Phòng khám đã hẹn lại ngày trả lời">
              {formatShortDay(newDue)}
            </Fact>
          )}
          {details?.extension_reason && (
            <Fact label="Lý do hẹn lại">{details.extension_reason}</Fact>
          )}
          {isAnswered && <Fact label="Phòng khám trả lời">{answer}</Fact>}
        </dl>
      </DialogContent>
    </Dialog>
  )
}
