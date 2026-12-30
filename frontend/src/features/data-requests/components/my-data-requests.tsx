import { useState } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  LoadFailure,
  dataRequestAboutLabels,
  dataRequestKindLabels,
  dataRequestStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { dataRequestQueries } from "../api/data-requests"
import { outcomeLabels } from "./data-request-details"
import { KeptParts } from "./kept-parts"
import { SendDataRequestDialog } from "./send-data-request-dialog"

export function MyDataRequests() {
  const query = useInfiniteQuery(dataRequestQueries.mine())
  const options = useQuery(dataRequestQueries.options())
  const [sending, setSending] = useState<"any" | "name" | null>(null)
  const requests = query.data?.pages.flatMap((page) => page.data_requests) ?? []
  const patients = options.data

  return (
    <>
      <Group
        title="Yêu cầu về dữ liệu cá nhân của bạn"
        actions={
          patients && (
            <>
              {patients.length > 0 && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setSending("name")}
                >
                  Báo sai họ tên, ngày sinh
                </Button>
              )}
              <Button
                variant="outline"
                size="sm"
                onClick={() => setSending("any")}
              >
                Gửi yêu cầu
              </Button>
            </>
          )
        }
      >
        {query.isError || options.isError ? (
          <LoadFailure
            error={query.error ?? options.error}
            onRetry={() => {
              void query.refetch()
              void options.refetch()
            }}
          />
        ) : requests.length === 0 ? (
          !query.isLoading && <EmptyState title="Bạn chưa gửi yêu cầu nào" />
        ) : (
          <ul>
            {requests.map((request) => (
              <MyDataRequest key={request.id} request={request} />
            ))}
          </ul>
        )}
        {query.hasNextPage && (
          <Button
            variant="ghost"
            disabled={query.isFetchingNextPage}
            onClick={() => void query.fetchNextPage()}
          >
            Xem thêm
          </Button>
        )}
      </Group>
      {sending && patients && (
        <SendDataRequestDialog
          patients={patients}
          isCorrectingName={sending === "name"}
          onClose={() => setSending(null)}
        />
      )}
    </>
  )
}

function MyDataRequest({ request }: { request: DataRequest }) {
  const { details, status } = request
  const isAnswered = status === "answered"
  const due = request.extended_due_on ?? request.due_on

  return (
    <li className="space-y-1 px-3 py-3 text-sm">
      <p className="flex flex-wrap justify-between gap-x-4">
        <span className="font-medium">
          Gửi ngày {formatShortDay(request.received_on)} ·{" "}
          {dataRequestKindLabels[request.kind]} ·{" "}
          {dataRequestAboutLabels[request.about]}
        </span>
        <span className="text-muted-foreground">
          {dataRequestStatusLabels[status]}
        </span>
      </p>
      <p className="line-clamp-3 whitespace-pre-wrap">{details?.content}</p>
      {!isAnswered && details?.plan && (
        <p>
          <span className="font-medium">Phòng khám sẽ xử lý: </span>
          {details.plan}
        </p>
      )}
      {!isAnswered && (
        <p className="text-muted-foreground">
          {request.is_overdue
            ? `Phòng khám đã trễ hạn. Hạn làm xong là ngày ${formatShortDay(due)}.`
            : `Phòng khám làm xong chậm nhất ngày ${formatShortDay(due)}.`}
        </p>
      )}
      {!isAnswered && details?.extension_reason && (
        <p className="text-muted-foreground">
          Lý do cần thêm thời gian: {details.extension_reason}
        </p>
      )}
      {isAnswered && details?.outcome && (
        <p className="whitespace-pre-wrap">
          <span className="font-medium">
            {outcomeLabels[details.outcome]}:{" "}
          </span>
          {details.answer}
        </p>
      )}
      {isAnswered && details && (
        <KeptParts kept={details.kept} erased={details.erased} />
      )}
    </li>
  )
}
