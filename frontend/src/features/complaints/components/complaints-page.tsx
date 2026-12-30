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
  complaintCategoryLabels,
  complaintDue,
  complaintStatusLabels,
  formatShortDay,
} from "@/features/home"
import type { Access, Complaint } from "@/features/home"
import { cn } from "@/lib/utils"

import { complaintQueries } from "../api/complaints"
import { ComplaintDialog } from "./complaint-dialog"
import { ComplaintForm } from "./complaint-form"
import { CalendarNote } from "./shared"

export function ComplaintsPage() {
  return (
    <WorkPage
      title="Khiếu nại gửi phòng khám"
      needs={[
        "complaints.receive",
        "complaints.manage",
        "complaints.clinical.answer",
        "complaints.head.answer",
      ]}
    >
      {(access) => <Complaints access={access} />}
    </WorkPage>
  )
}

const shownLabels = { all: "Tất cả", overdue: "Quá hạn" }

function Complaints({ access }: { access: Access }) {
  const [shown, setShown] = useState<keyof typeof shownLabels>("all")
  const query = useInfiniteQuery(complaintQueries.followed(shown === "overdue"))
  const [openedId, setOpenedId] = useState<string | null>(null)
  const [isRecording, setIsRecording] = useState(false)
  const complaints = query.data?.pages.flatMap((page) => page.complaints) ?? []

  return (
    <>
      <Group
        title="Danh sách khiếu nại"
        actions={
          access.nodes.includes("complaints.receive") && (
            <Button size="sm" onClick={() => setIsRecording(true)}>
              <PlusIcon aria-hidden />
              Ghi khiếu nại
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
        <CalendarNote calendar={query.data?.pages[0].calendar} />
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
        ) : complaints.length === 0 ? (
          <EmptyState
            title={
              shown === "overdue"
                ? "Không có khiếu nại nào quá hạn"
                : "Chưa có khiếu nại nào"
            }
          />
        ) : (
          <ul>
            {complaints.map((complaint) => (
              <li key={complaint.id}>
                <ComplaintRow
                  complaint={complaint}
                  onOpen={() => setOpenedId(complaint.id)}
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
        <ComplaintDialog id={openedId} onClose={() => setOpenedId(null)} />
      )}
      {isRecording && (
        <ComplaintForm access={access} onClose={() => setIsRecording(false)} />
      )}
    </>
  )
}

function deadlineOf(complaint: Complaint) {
  const due = complaintDue(complaint)
  if (!due) return "Đã trả lời"

  const task = due === complaint.ack_due_on ? "báo đã nhận" : "trả lời"
  const deadline = `${task} ${formatShortDay(due)}`
  return complaint.is_overdue ? `Quá hạn ${deadline}` : `Hạn ${deadline}`
}

function ComplaintRow({
  complaint,
  onOpen,
}: {
  complaint: Complaint
  onOpen: () => void
}) {
  return (
    <button
      type="button"
      className="flex min-h-11 w-full items-center gap-3 rounded-lg px-3 py-1.5 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
      onClick={onOpen}
    >
      <span className="w-12 shrink-0 text-muted-foreground tabular-nums sm:w-24">
        Nhận {formatShortDay(complaint.received_on)}
      </span>
      <span className="min-w-0 flex-1 truncate">
        <span className="font-medium">
          {complaintCategoryLabels[complaint.category]}
        </span>
        {complaint.details && (
          <span className="text-muted-foreground">
            {" · "}
            {complaint.details.sender_name}
          </span>
        )}
      </span>
      <span className="hidden w-24 shrink-0 text-muted-foreground sm:block">
        {complaintStatusLabels[complaint.status]}
      </span>
      <span
        className={cn(
          "w-24 shrink-0 text-right text-muted-foreground tabular-nums sm:w-52",
          complaint.is_overdue && "font-medium text-destructive"
        )}
      >
        {deadlineOf(complaint)}
      </span>
    </button>
  )
}
