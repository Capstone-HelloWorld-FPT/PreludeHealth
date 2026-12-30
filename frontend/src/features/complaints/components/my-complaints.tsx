import { useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Group,
  LoadFailure,
  OpenableRow,
  complaintCategoryLabels,
  currentStepOf,
  formatShortDay,
  timeLeft,
} from "@/features/home"
import type { Complaint } from "@/features/home"
import { cn } from "@/lib/utils"

import { complaintQueries } from "../api/complaints"
import { stepsOf } from "./complaint-steps"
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
      {isSending && (
        <SendComplaintDialog
          answerWorkingDays={query.data?.pages[0].answer_working_days ?? null}
          onClose={() => setIsSending(false)}
        />
      )}
    </>
  )
}

function deadlineOf(complaint: Complaint) {
  if (complaint.status === "answered") return "Mở để đọc câu trả lời."

  const due = complaint.extended_due_on ?? complaint.answer_due_on
  return `Trả lời chậm nhất ngày ${formatShortDay(due)}, ${timeLeft(due)}.`
}

function MyComplaint({
  complaint,
  onOpen,
}: {
  complaint: Complaint
  onOpen: () => void
}) {
  return (
    <li>
      <OpenableRow onOpen={onOpen}>
        <span className="block font-medium">
          Gửi ngày {formatShortDay(complaint.received_on)} ·{" "}
          {complaintCategoryLabels[complaint.category]}
        </span>
        <span className="line-clamp-2 whitespace-pre-wrap">
          {complaint.details?.content}
        </span>
        <span className="block">{currentStepOf(stepsOf(complaint))}</span>
        <span
          className={cn(
            "block text-muted-foreground",
            complaint.is_overdue && "font-medium text-destructive"
          )}
        >
          {deadlineOf(complaint)}
        </span>
      </OpenableRow>
    </li>
  )
}
