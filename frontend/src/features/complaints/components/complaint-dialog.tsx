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
import {
  Fact,
  Loaded,
  complaintCategoryLabels,
  complaintStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { Complaint, ComplaintAction } from "@/features/home"

import { complaintQueries } from "../api/complaints"
import { ActionForm } from "./complaint-actions"
import { ComplaintDetails } from "./complaint-details"

const channelLabels: Record<Complaint["channel"], string> = {
  app: "Ứng dụng",
  counter: "Tại quầy",
  phone: "Điện thoại",
}

const actionLabels: Record<ComplaintAction, string> = {
  acknowledge: "Báo đã nhận",
  answer: "Trả lời",
  reroute: "Chuyển loại",
  extend: "Gia hạn",
}

export function ComplaintDialog({
  id,
  onClose,
}: {
  id: string
  onClose: () => void
}) {
  const query = useQuery(complaintQueries.detail(id))

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Khiếu nại</DialogTitle>
          <DialogDescription>
            {query.data &&
              `${complaintCategoryLabels[query.data.category]}, nhận ngày ${formatShortDay(query.data.received_on)}`}
          </DialogDescription>
        </DialogHeader>
        <Loaded query={query}>
          {(complaint) => (
            <OpenedComplaint complaint={complaint} onDone={onClose} />
          )}
        </Loaded>
      </DialogContent>
    </Dialog>
  )
}

function OpenedComplaint({
  complaint,
  onDone,
}: {
  complaint: Complaint
  onDone: () => void
}) {
  const [action, setAction] = useState<ComplaintAction | null>(null)
  const { details, actions, extended_due_on } = complaint

  return (
    <>
      <dl className="grid grid-cols-2 gap-3">
        <Fact label="Trạng thái">
          {complaintStatusLabels[complaint.status]}
          {complaint.is_overdue && (
            <span className="text-destructive"> · Quá hạn</span>
          )}
        </Fact>
        <Fact label="Kênh">{channelLabels[complaint.channel]}</Fact>
        <Fact label="Hạn báo đã nhận">
          {formatShortDay(complaint.ack_due_on)}
        </Fact>
        <Fact label="Hạn trả lời">
          {formatShortDay(complaint.answer_due_on)}
        </Fact>
        {extended_due_on && (
          <Fact label="Hạn mới">{formatShortDay(extended_due_on)}</Fact>
        )}
      </dl>
      {details ? (
        <ComplaintDetails details={details} />
      ) : (
        <p className="text-muted-foreground">
          Chỉ người trả lời xem được nội dung.
        </p>
      )}
      {complaint.needs_paper_answer && (
        <Alert>
          <AlertDescription>
            Không ai trong ứng dụng được trả lời khiếu nại này. Phòng khám trả
            lời bằng thư, rồi ghi lại ở đây sau khi gửi.
          </AlertDescription>
        </Alert>
      )}
      {action ? (
        <ActionForm
          action={action}
          complaint={complaint}
          onDone={onDone}
          onBack={() => setAction(null)}
        />
      ) : (
        actions.length > 0 && (
          <DialogFooter>
            {actions.map((it) => (
              <Button
                key={it}
                variant={it === "answer" ? "default" : "outline"}
                onClick={() => setAction(it)}
              >
                {it === "answer" && complaint.needs_paper_answer
                  ? "Ghi đã gửi thư"
                  : actionLabels[it]}
              </Button>
            ))}
          </DialogFooter>
        )
      )}
    </>
  )
}
