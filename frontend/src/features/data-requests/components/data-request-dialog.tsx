import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import {
  Fact,
  Loaded,
  ScrollingDialog,
  dataRequestAboutLabels,
  dataRequestKindLabels,
  dataRequestStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { DataRequest, DataRequestAction } from "@/features/home"

import { dataRequestQueries } from "../api/data-requests"
import { ActionForm } from "./data-request-actions"
import { DataRequestDetails } from "./data-request-details"
import { channelWays } from "./data-request-words"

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
  const [action, setAction] = useState<DataRequestAction | null>(null)
  const back = () => setAction(null)
  const actions = (!action && query.data?.actions) || []

  return (
    <ScrollingDialog
      title="Yêu cầu về dữ liệu cá nhân"
      description={
        query.data &&
        `${dataRequestKindLabels[query.data.kind]}, nhận ngày ${formatShortDay(query.data.received_on)}`
      }
      onBack={action ? back : undefined}
      onClose={onClose}
      footer={
        actions.length > 0 && (
          <DialogFooter className="flex-row flex-wrap justify-end">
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
      }
    >
      <Loaded query={query}>
        {(request) => (
          <OpenedRequest request={request} action={action} onDone={onClose} />
        )}
      </Loaded>
    </ScrollingDialog>
  )
}

function OpenedRequest({
  request,
  action,
  onDone,
}: {
  request: DataRequest
  action: DataRequestAction | null
  onDone: () => void
}) {
  const { details, extended_due_on } = request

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
        <Fact label="Người xử lý yêu cầu">
          {handlerLabels[request.handler]}
        </Fact>
        <Fact label="Cách yêu cầu">{channelWays[request.channel]}</Fact>
        <Fact label="Hạn báo cho người yêu cầu cách xử lý">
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
          Bạn không có quyền đọc nội dung yêu cầu này. Người xử lý yêu cầu đọc
          được.
        </p>
      )}
      {action && (
        <ActionForm action={action} request={request} onDone={onDone} />
      )}
    </>
  )
}
