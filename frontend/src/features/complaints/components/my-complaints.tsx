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
import { MyComplaintDialog } from "./my-complaint-dialog"
import { SendComplaintDialog } from "./send-complaint-dialog"
import { CalendarNote } from "./shared"

export function MyComplaints() {
  const query = useInfiniteQuery(complaintQueries.mine())
  const [isSending, setIsSending] = useState(false)
  const [opened, setOpened] = useState<Complaint | null>(null)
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
                <MyComplaint
                  key={complaint.id}
                  complaint={complaint}
                  onOpen={() => setOpened(complaint)}
                />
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
      {opened && (
        <MyComplaintDialog complaint={opened} onClose={() => setOpened(null)} />
      )}
      {isSending && <SendComplaintDialog onClose={() => setIsSending(false)} />}
    </>
  )
}

function whatComesNext(complaint: Complaint) {
  if (complaint.status === "answered") return "Bấm để đọc câu trả lời."

  const due = formatShortDay(
    complaint.extended_due_on ?? complaint.answer_due_on
  )
  return complaint.is_overdue
    ? `Đã quá hạn trả lời, ngày ${due}.`
    : `Phòng khám trả lời chậm nhất ngày ${due}.`
}

function MyComplaint({
  complaint,
  onOpen,
}: {
  complaint: Complaint
  onOpen: () => void
}) {
  const { details, status } = complaint

  return (
    <li>
      <button
        type="button"
        className="w-full space-y-1 rounded-lg px-3 py-3 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
        onClick={onOpen}
      >
        <span className="flex flex-wrap justify-between gap-x-4">
          <span className="font-medium">
            Gửi ngày {formatShortDay(complaint.received_on)} ·{" "}
            {complaintCategoryLabels[complaint.category]}
          </span>
          <span className="text-muted-foreground">
            {complaintStatusLabels[status]}
          </span>
        </span>
        <span className="line-clamp-2 whitespace-pre-wrap">
          {details?.content}
        </span>
        <span className="block text-muted-foreground">
          {whatComesNext(complaint)}
        </span>
      </button>
    </li>
  )
}
