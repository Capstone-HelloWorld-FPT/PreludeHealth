import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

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
  dataRequestAboutLabels,
  dataRequestKindLabels,
  dataRequestStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { DataRequest, DataRequestAction } from "@/features/home"

import { dataRequestQueries } from "../api/data-requests"
import { ActionForm } from "./data-request-actions"
import { DataRequestDetails } from "./data-request-details"

export const handlerLabels: Record<DataRequest["handler"], string> = {
  reception: "Lễ tân",
  main_doctor: "Bác sĩ chính",
  admin: "Quản trị",
}

const actionLabels: Record<DataRequestAction, string> = {
  acknowledge: "Báo cách xử lý",
  answer: "Trả lời yêu cầu",
  reassign: "Chuyển người xử lý",
  extend: "Hẹn ngày làm xong mới",
}

export function DataRequestDialog({
  id,
  onClose,
}: {
  id: string
  onClose: () => void
}) {
  const query = useQuery(dataRequestQueries.loggedDetail(id))

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            Yêu cầu về dữ liệu cá nhân
          </DialogTitle>
          <DialogDescription>
            {query.data &&
              `${dataRequestKindLabels[query.data.kind]}, nhận ngày ${formatShortDay(query.data.received_on)}`}
          </DialogDescription>
        </DialogHeader>
        <Loaded query={query}>
          {(request) => <OpenedRequest request={request} onDone={onClose} />}
        </Loaded>
      </DialogContent>
    </Dialog>
  )
}

function OpenedRequest({
  request,
  onDone,
}: {
  request: DataRequest
  onDone: () => void
}) {
  const [action, setAction] = useState<DataRequestAction | null>(null)
  const { details, actions, extended_due_on } = request

  return (
    <>
      <dl className="grid grid-cols-2 gap-3">
        <Fact label="Tình trạng">
          {dataRequestStatusLabels[request.status]}
          {request.is_overdue && (
            <span className="text-destructive"> · Quá hạn</span>
          )}
        </Fact>
        <Fact label="Yêu cầu về phần dữ liệu">
          {dataRequestAboutLabels[request.about]}
        </Fact>
        <Fact label="Người xử lý">{handlerLabels[request.handler]}</Fact>
        <Fact label="Nhận qua">
          {request.channel === "app" ? "Trong ứng dụng" : "Tại quầy"}
        </Fact>
        <Fact label="Hạn báo cách xử lý">
          {formatShortDay(request.ack_due_on)}
        </Fact>
        <Fact label="Hạn làm xong">{formatShortDay(request.due_on)}</Fact>
        {extended_due_on && (
          <Fact label="Hạn làm xong mới">
            {formatShortDay(extended_due_on)}
          </Fact>
        )}
      </dl>
      {details ? (
        <DataRequestDetails details={details} />
      ) : (
        <p className="text-muted-foreground">
          Chỉ người xử lý xem được nội dung.
        </p>
      )}
      {action ? (
        <ActionForm
          action={action}
          request={request}
          onDone={onDone}
          onBack={() => setAction(null)}
        />
      ) : (
        actions.length > 0 && (
          <DialogFooter className="flex-wrap">
            {actions.map((it) => (
              <Button
                key={it}
                variant={it === "answer" ? "default" : "outline"}
                onClick={() => setAction(it)}
              >
                {actionLabels[it]}
              </Button>
            ))}
          </DialogFooter>
        )
      )}
    </>
  )
}
