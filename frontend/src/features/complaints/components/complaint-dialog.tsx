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
  formatShortDay,
} from "@/features/home"
import type { Complaint, ComplaintAction } from "@/features/home"

import { complaintQueries } from "../api/complaints"
import { ActionForm } from "./complaint-actions"
import { ComplaintDetails } from "./complaint-details"
import { ComplaintProgress } from "./complaint-progress"

const channelLabels: Record<Complaint["channel"], string> = {
  app: "Trong ứng dụng",
  counter: "Tại quầy",
  phone: "Điện thoại",
}

const actionLabels: Record<ComplaintAction, string> = {
  acknowledge: "Ghi đã báo người gửi",
  answer: "Trả lời khiếu nại",
  reroute: "Đổi loại khiếu nại",
  extend: "Hẹn ngày trả lời mới",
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
          <DialogTitle className="text-lg">Chi tiết khiếu nại</DialogTitle>
          <DialogDescription>
            {query.data &&
              `Khiếu nại ${complaintCategoryLabels[query.data.category].toLowerCase()}, phòng khám nhận ngày ${formatShortDay(query.data.received_on)}`}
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
      <ComplaintProgress complaint={complaint} />
      <dl className="grid grid-cols-2 gap-3">
        <Fact label="Nhận qua">{channelLabels[complaint.channel]}</Fact>
        {complaint.status === "received" && (
          <Fact label="Hạn báo cho người gửi là đã nhận">
            {formatShortDay(complaint.ack_due_on)}
          </Fact>
        )}
        <Fact label="Hạn trả lời">
          {formatShortDay(complaint.answer_due_on)}
        </Fact>
        {extended_due_on && (
          <Fact label="Hạn trả lời mới">{formatShortDay(extended_due_on)}</Fact>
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
