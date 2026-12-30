import { useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Choice,
  Group,
  LoadFailure,
  OpenableRow,
  WorkPage,
  dataRequestAboutLabels,
  dataRequestDue,
  dataRequestKindLabels,
  formatShortDay,
} from "@/features/home"
import type { Access, DataRequest } from "@/features/home"

import { dataRequestQueries } from "../api/data-requests"
import { DataRequestDialog } from "./data-request-dialog"
import { DataRequestForm } from "./data-request-form"
import { stepsOf } from "./data-request-steps"

export function DataRequestsPage() {
  return (
    <WorkPage
      title="Yêu cầu về dữ liệu cá nhân"
      needs={[
        "data_requests.receive",
        "data_requests.manage",
        "data_requests.clinical.answer",
        "patients.roadmaps.approve",
      ]}
    >
      {(access) => <DataRequests access={access} />}
    </WorkPage>
  )
}

const shownLabels = { all: "Tất cả", overdue: "Quá hạn" }

function DataRequests({ access }: { access: Access }) {
  const [shown, setShown] = useState<keyof typeof shownLabels>("all")
  const query = useInfiniteQuery(
    dataRequestQueries.followed(shown === "overdue")
  )
  const [openedId, setOpenedId] = useState<string | null>(null)
  const [isRecording, setIsRecording] = useState(false)
  const requests = query.data?.pages.flatMap((page) => page.data_requests) ?? []

  return (
    <>
      <Group
        title="Danh sách yêu cầu"
        actions={
          access.nodes.includes("data_requests.receive") && (
            <Button size="sm" onClick={() => setIsRecording(true)}>
              <PlusIcon aria-hidden />
              Ghi yêu cầu
            </Button>
          )
        }
      >
        <Choice
          label="Hiển thị"
          options={shownLabels}
          value={shown}
          onChange={setShown}
        />
        {query.isError ? (
          <LoadFailure
            error={query.error}
            onRetry={() => void query.refetch()}
          />
        ) : query.isLoading ? (
          <div className="space-y-2 px-3 py-2" aria-hidden>
            <Skeleton className="h-9 w-full" />
            <Skeleton className="h-9 w-full" />
          </div>
        ) : requests.length === 0 ? (
          <EmptyState
            title={
              shown === "overdue"
                ? "Không có yêu cầu nào quá hạn"
                : "Chưa có yêu cầu nào"
            }
          />
        ) : (
          <ul>
            {requests.map((request) => (
              <li key={request.id}>
                <RequestRow
                  request={request}
                  onOpen={() => setOpenedId(request.id)}
                />
              </li>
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
      {openedId && (
        <DataRequestDialog id={openedId} onClose={() => setOpenedId(null)} />
      )}
      {isRecording && (
        <DataRequestForm
          access={access}
          onClose={() => setIsRecording(false)}
        />
      )}
    </>
  )
}

function RequestRow({
  request,
  onOpen,
}: {
  request: DataRequest
  onOpen: () => void
}) {
  const receivedOn = formatShortDay(request.received_on)
  const kind = dataRequestKindLabels[request.kind]
  const who =
    request.details?.requester_name ?? dataRequestAboutLabels[request.about]

  return (
    <OpenableRow
      openLabel={`Xem chi tiết yêu cầu nhận ngày ${receivedOn}: ${kind}, ${who}`}
      steps={stepsOf(request)}
      due={dataRequestDue(request) ?? null}
      isOverdue={request.is_overdue}
      onOpen={onOpen}
    >
      <p className="text-muted-foreground">Nhận ngày {receivedOn}</p>
      <p>
        <span className="font-medium">{kind}</span>
        <span className="text-muted-foreground"> · {who}</span>
      </p>
    </OpenableRow>
  )
}
