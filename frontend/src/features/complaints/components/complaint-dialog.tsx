import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import {
  Loaded,
  ScrollingDialog,
  complaintCategoryLabels,
  formatShortDay,
} from "@/features/home"
import type { Complaint, ComplaintAction } from "@/features/home"

import { complaintQueries } from "../api/complaints"
import { ActionForm } from "./complaint-actions"
import { ComplaintDeadlines } from "./complaint-deadlines"
import { ComplaintDetails } from "./complaint-details"
import { ComplaintProgress } from "./complaint-progress"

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
  const [action, setAction] = useState<ComplaintAction | null>(null)
  const back = () => setAction(null)
  const offered = !action && query.data?.actions.length ? query.data : null

  return (
    <ScrollingDialog
      title="Chi tiết khiếu nại"
      description={
        query.data &&
        `Khiếu nại ${complaintCategoryLabels[query.data.category].toLowerCase()}, phòng khám nhận ngày ${formatShortDay(query.data.received_on)}`
      }
      onBack={action ? back : undefined}
      onClose={onClose}
      footer={
        offered && (
          <DialogFooter className="flex-row flex-wrap justify-end">
            {offered.actions.map((it) => (
              <Button
                key={it}
                variant={it === "answer" ? "default" : "outline"}
                onClick={() => setAction(it)}
              >
                {it === "answer" && offered.needs_paper_answer
                  ? "Ghi đã gửi thư"
                  : actionLabels[it]}
              </Button>
            ))}
          </DialogFooter>
        )
      }
    >
      <Loaded query={query}>
        {(complaint) => (
          <OpenedComplaint
            complaint={complaint}
            action={action}
            onDone={onClose}
          />
        )}
      </Loaded>
    </ScrollingDialog>
  )
}

function OpenedComplaint({
  complaint,
  action,
  onDone,
}: {
  complaint: Complaint
  action: ComplaintAction | null
  onDone: () => void
}) {
  const { details } = complaint

  return (
    <>
      <ComplaintProgress complaint={complaint} withDates={false} />
      <ComplaintDeadlines complaint={complaint} />
      {details ? (
        <ComplaintDetails complaint={complaint} />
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
      {action && (
        <ActionForm action={action} complaint={complaint} onDone={onDone} />
      )}
    </>
  )
}
