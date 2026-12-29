import { useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  LoadFailure,
  complaintCategoryLabels,
  complaintStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { complaintQueries } from "../api/complaints"
import { SendComplaintDialog } from "./send-complaint-dialog"
import { CalendarNote } from "./shared"

export function MyComplaints() {
  const query = useInfiniteQuery(complaintQueries.mine())
  const [isSending, setIsSending] = useState(false)
  const complaints = query.data?.pages.flatMap((page) => page.complaints) ?? []

  return (
    <>
      <Group
        title="Khiếu nại của bạn"
        actions={
          <Button
            variant="outline"
            size="sm"
            onClick={() => setIsSending(true)}
          >
            Gửi khiếu nại
          </Button>
        }
      >
        {query.isError ? (
          <LoadFailure
            error={query.error}
            onRetry={() => void query.refetch()}
          />
        ) : complaints.length === 0 ? (
          !query.isLoading && <EmptyState title="Bạn chưa gửi khiếu nại nào" />
        ) : (
          <>
            <CalendarNote calendar={query.data?.pages[0].calendar} />
            <ul>
              {complaints.map((complaint) => (
                <MyComplaint key={complaint.id} complaint={complaint} />
              ))}
            </ul>
          </>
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
      {isSending && <SendComplaintDialog onClose={() => setIsSending(false)} />}
    </>
  )
}

function MyComplaint({ complaint }: { complaint: Complaint }) {
  const { details, status } = complaint
  const isAnswered = status === "answered"
  const due = complaint.extended_due_on ?? complaint.answer_due_on

  return (
    <li className="space-y-1 px-3 py-3 text-sm">
      <p className="flex flex-wrap justify-between gap-x-4">
        <span className="font-medium">
          Gửi ngày {formatShortDay(complaint.received_on)} ·{" "}
          {complaintCategoryLabels[complaint.category]}
        </span>
        <span className="text-muted-foreground">
          {complaintStatusLabels[status]}
        </span>
      </p>
      <p className="line-clamp-3 whitespace-pre-wrap">{details?.content}</p>
      {!isAnswered && (
        <p className="text-muted-foreground">
          {complaint.is_overdue
            ? `Đã quá hạn trả lời, ngày ${formatShortDay(due)}.`
            : `Phòng khám trả lời chậm nhất ngày ${formatShortDay(due)}.`}
        </p>
      )}
      {!isAnswered && details?.extension_reason && (
        <p className="text-muted-foreground">
          Lý do cần thêm thời gian: {details.extension_reason}
        </p>
      )}
      {details?.answer && (
        <p className="whitespace-pre-wrap">
          <span className="font-medium">Trả lời: </span>
          {details.answer}
        </p>
      )}
      {isAnswered && !details?.answer && (
        <p>Phòng khám gửi câu trả lời cho bạn bằng giấy.</p>
      )}
    </li>
  )
}
