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
  WorkPage,
  dataRequestAboutLabels,
  dataRequestDue,
  dataRequestKindLabels,
  dataRequestStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { Access, DataRequest } from "@/features/home"
import { cn } from "@/lib/utils"

import { dataRequestQueries } from "../api/data-requests"
import { DataRequestDialog } from "./data-request-dialog"
import { DataRequestForm } from "./data-request-form"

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

function deadlineOf(request: DataRequest) {
  const due = dataRequestDue(request)
  if (!due) return "Đã trả lời"

  const task = due === request.ack_due_on ? "báo cách xử lý" : "làm xong"
  const deadline = `${task} ${formatShortDay(due)}`
  return request.is_overdue ? `Quá hạn ${deadline}` : `Hạn ${deadline}`
}

function RequestRow({
  request,
  onOpen,
}: {
  request: DataRequest
  onOpen: () => void
}) {
  return (
    <button
      type="button"
      className="flex min-h-11 w-full items-center gap-3 rounded-lg px-3 py-1.5 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
      onClick={onOpen}
    >
      <span className="w-12 shrink-0 text-muted-foreground tabular-nums sm:w-24">
        Nhận {formatShortDay(request.received_on)}
      </span>
      <span className="min-w-0 flex-1 truncate">
        <span className="font-medium">
          {dataRequestKindLabels[request.kind]}
        </span>
        <span className="text-muted-foreground">
          {" · "}
          {request.details?.requester_name ??
            dataRequestAboutLabels[request.about]}
        </span>
      </span>
      <span className="hidden w-24 shrink-0 text-muted-foreground sm:block">
        {dataRequestStatusLabels[request.status]}
      </span>
      <span
        className={cn(
          "w-24 shrink-0 text-right text-muted-foreground tabular-nums sm:w-52",
          request.is_overdue && "font-medium text-destructive"
        )}
      >
        {deadlineOf(request)}
      </span>
    </button>
  )
}
