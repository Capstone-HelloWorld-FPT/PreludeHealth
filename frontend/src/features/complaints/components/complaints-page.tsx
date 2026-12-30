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
  complaintCategoryLabels,
  complaintDue,
  formatShortDay,
} from "@/features/home"
import type { Access, Complaint } from "@/features/home"

import { complaintQueries } from "../api/complaints"
import { ComplaintDialog } from "./complaint-dialog"
import { ComplaintForm } from "./complaint-form"
import { stepsOf } from "./complaint-steps"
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

function ComplaintRow({
  complaint,
  onOpen,
}: {
  complaint: Complaint
  onOpen: () => void
}) {
  const receivedOn = formatShortDay(complaint.received_on)
  const category = complaintCategoryLabels[complaint.category]
  const sender = complaint.details?.sender_name
  const which = [`khiếu nại nhận ngày ${receivedOn}: ${category}`, sender]
    .filter(Boolean)
    .join(", ")

  return (
    <OpenableRow
      openLabel={`Xem chi tiết ${which}`}
      steps={stepsOf(complaint)}
      due={complaintDue(complaint) ?? null}
      isOverdue={complaint.is_overdue}
      onOpen={onOpen}
    >
      <p className="text-muted-foreground">Nhận ngày {receivedOn}</p>
      <p>
        <span className="font-medium">{category}</span>
        {sender && <span className="text-muted-foreground"> · {sender}</span>}
      </p>
    </OpenableRow>
  )
}
