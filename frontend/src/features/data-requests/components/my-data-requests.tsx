import { useState } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  LoadFailure,
  OpenableRow,
  dataRequestAboutLabels,
  dataRequestDue,
  dataRequestKindLabels,
  formatShortDay,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { dataRequestQueries } from "../api/data-requests"
import { outcomeLabels } from "./data-request-details"
import { stepsOf } from "./data-request-steps"
import { MyDataRequestDialog } from "./my-data-request-dialog"
import { SendDataRequestDialog } from "./send-data-request-dialog"

export function MyDataRequests() {
  const query = useInfiniteQuery(dataRequestQueries.mine())
  const options = useQuery(dataRequestQueries.options())
  const [sending, setSending] = useState<"any" | "name" | null>(null)
  const [opened, setOpened] = useState<DataRequest | null>(null)
  const requests = query.data?.pages.flatMap((page) => page.data_requests) ?? []
  const askOptions = options.data

  return (
    <>
      <Group
        title="Yêu cầu về dữ liệu cá nhân của bạn"
        actions={
          askOptions && (
            <>
              {askOptions.patients.length > 0 && (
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
              <MyDataRequest
                key={request.id}
                request={request}
                onOpen={() => setOpened(request)}
              />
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
      {opened && (
        <MyDataRequestDialog request={opened} onClose={() => setOpened(null)} />
      )}
      {sending && askOptions && (
        <SendDataRequestDialog
          options={askOptions}
          isCorrectingName={sending === "name"}
          onClose={() => setSending(null)}
        />
      )}
    </>
  )
}

function MyDataRequest({
  request,
  onOpen,
}: {
  request: DataRequest
  onOpen: () => void
}) {
  const sentOn = formatShortDay(request.received_on)
  const kind = dataRequestKindLabels[request.kind]
  const outcome = request.details?.outcome

  return (
    <li>
      <OpenableRow
        openLabel={`Xem chi tiết yêu cầu gửi ngày ${sentOn}: ${kind}`}
        steps={stepsOf(request)}
        due={dataRequestDue(request) ?? null}
        isOverdue={request.is_overdue}
        onOpen={onOpen}
      >
        <p className="font-medium">
          Gửi ngày {sentOn} · {kind} · {dataRequestAboutLabels[request.about]}
        </p>
        <p className="line-clamp-2 whitespace-pre-wrap">
          {request.details?.content}
        </p>
        {outcome && <p>Kết quả: {outcomeLabels[outcome]}</p>}
      </OpenableRow>
    </li>
  )
}
