import { useState } from "react"
import { Link } from "@tanstack/react-router"
import {
  ActivityIcon,
  ClipboardCheckIcon,
  ClipboardListIcon,
  DatabaseIcon,
  DoorOpenIcon,
  FileClockIcon,
  HeartPulseIcon,
  MessageSquareTextIcon,
  MessageSquareWarningIcon,
  NotebookPenIcon,
  PhoneIcon,
  ScaleIcon,
  ShieldAlertIcon,
  UserRoundCogIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

import { formatAge, formatMoment, formatShortDay } from "../../clinic-time"
import { complaintDue } from "../../complaint-due"
import { dataRequestDue } from "../../data-request-due"
import { useNow } from "../../hooks/use-now"
import { nextDeadline } from "../../hooks/use-tasks"
import type { Tasks } from "../../hooks/use-tasks"
import {
  callLabels,
  closeReasonLabels,
  complaintCategoryLabels,
  dataRequestAboutLabels,
  skillLabels,
  stageLabels,
  timeStageLabels,
  symptomLabels,
} from "../../labels"
import type { DialogTask, Task } from "../../types"
import { Group, GroupNote } from "../group"
import { TaskDialog } from "./task-dialog"

const SHOWN = 6

/** What waits for the account, one line each. A line opens its form or its page. */
export function TaskList({
  tasks: { tasks, isLoading, failed, retry, hidesLogged },
  onShowLogged,
}: {
  tasks: Tasks
  onShowLogged: () => void
}) {
  const [showsAll, setShowsAll] = useState(false)
  const [open, setOpen] = useState<DialogTask | null>(null)
  // A count that leaves something out would mislead.
  const isComplete = !isLoading && !hidesLogged && failed.length === 0
  const show = (
    <Button variant="outline" size="sm" onClick={onShowLogged}>
      Hiển thị
    </Button>
  )

  return (
    <Group
      title="Cần bạn xử lý"
      count={isComplete ? tasks.length : undefined}
      actions={
        tasks.length > SHOWN && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setShowsAll(!showsAll)}
          >
            {showsAll ? "Thu gọn" : `Xem tất cả ${tasks.length}`}
          </Button>
        )
      }
    >
      {failed.length > 0 && (
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={retry}>
              Thử lại
            </Button>
          }
        >
          Không tải được {failed.join(", ")}. Có thể có việc đang chờ ở đó.
        </GroupNote>
      )}
      {/* Next to tasks it is only a line, so that they stay the focus. */}
      {hidesLogged && tasks.length > 0 && (
        <GroupNote action={show}>
          Một số việc đang được ẩn. Việc mở xem sẽ được ghi vào nhật ký.
        </GroupNote>
      )}
      {tasks.length > 0 ? (
        <ul>
          {(showsAll ? tasks : tasks.slice(0, SHOWN)).map((task) => (
            <TaskRow
              key={`${task.kind}-${task.id}`}
              task={task}
              onOpen={setOpen}
            />
          ))}
        </ul>
      ) : isLoading ? (
        <div className="space-y-2 px-3 py-3" aria-hidden>
          <Skeleton className="h-6 w-2/3" />
          <Skeleton className="h-6 w-1/2" />
        </div>
      ) : hidesLogged ? (
        <EmptyState
          title="Một số việc đang được ẩn"
          description="Gồm chỉ định tập, đề nghị, đổi bác sĩ, đóng đợt điều trị, khiếu nại và việc quyết thay người bệnh. Việc mở xem sẽ được ghi vào nhật ký."
          action={show}
        />
      ) : (
        isComplete && (
          <EmptyState title="Hiện không có việc nào cần bạn xử lý." />
        )
      )}

      {open && (
        <TaskDialog
          key={`${open.kind}-${open.id}`}
          task={open}
          onClose={() => setOpen(null)}
        />
      )}
    </Group>
  )
}

const rowClass =
  "flex min-h-11 w-full items-center gap-3 rounded-lg px-3 py-1.5 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"

function TaskRow({
  task,
  onOpen,
}: {
  task: Task
  onOpen: (task: DialogTask) => void
}) {
  return (
    <li>
      {task.kind === "assessment" ? (
        <Link
          to="/assessments/$orderId"
          params={{ orderId: task.id }}
          className={rowClass}
        >
          <TaskLine task={task} />
        </Link>
      ) : task.kind === "complaint" ? (
        <Link to="/complaints" className={rowClass}>
          <TaskLine task={task} />
        </Link>
      ) : task.kind === "data_request" ? (
        <Link to="/data-requests" className={rowClass}>
          <TaskLine task={task} />
        </Link>
      ) : (
        <button type="button" className={rowClass} onClick={() => onOpen(task)}>
          <TaskLine task={task} />
        </button>
      )}
    </li>
  )
}

function TaskLine({ task }: { task: Task }) {
  const now = useNow()
  const { icon: Icon, title, detail } = describe(task)
  const deadline = deadlineOf(task, now)

  return (
    <>
      <Icon
        aria-hidden
        className={cn(
          "size-4 shrink-0 text-muted-foreground",
          (task.kind === "breach" || task.kind === "alert") &&
            "text-destructive"
        )}
      />
      <span className="min-w-0 flex-1 sm:flex sm:items-baseline sm:gap-3">
        <span className="block truncate font-medium sm:shrink-0">{title}</span>
        <span className="block truncate text-muted-foreground">
          {subjectOf(task)}
          {" · "}
          {detail}
        </span>
      </span>
      <span
        className={cn(
          "shrink-0 text-xs text-muted-foreground",
          deadline?.isLate && "font-medium text-destructive"
        )}
      >
        {deadline
          ? `${deadline.isLate ? "Quá hạn" : "Hạn"} ${deadline.when}`
          : formatAge(task.since)}
      </span>
    </>
  )
}

function subjectOf(task: Task) {
  switch (task.kind) {
    case "breach":
      return task.item.data_kinds
    case "complaint":
      return complaintCategoryLabels[task.item.category]
    case "data_request":
      return dataRequestAboutLabels[task.item.about]
    default:
      return task.item.patient.full_name
  }
}

function deadlineOf(task: Task, now: number) {
  if (task.kind === "complaint") {
    const day = complaintDue(task.item)
    if (!day) return null
    return { when: formatShortDay(day), isLate: task.item.is_overdue }
  }
  if (task.kind === "data_request") {
    const day = dataRequestDue(task.item)
    if (!day) return null
    return { when: formatShortDay(day), isLate: task.item.is_overdue }
  }
  const due = task.kind === "breach" ? nextDeadline(task.item) : null
  if (!due) return null
  return { when: formatMoment(due), isLate: Date.parse(due) < now }
}

function versionWithName(item: { version_no: number; name?: string }) {
  return item.name ? `${item.version_no} (${item.name})` : `${item.version_no}`
}

function describe(task: Task): {
  icon: LucideIcon
  title: string
  detail: string
} {
  switch (task.kind) {
    case "alert":
      return {
        icon: HeartPulseIcon,
        title:
          task.item.level === "urgent"
            ? "Thấy không ổn, khẩn cấp"
            : "Thấy không ổn",
        detail: task.item.symptoms.map((it) => symptomLabels[it]).join(", "),
      }
    case "call":
      return {
        icon: PhoneIcon,
        title: "Cuộc gọi cần thực hiện",
        detail: callLabels[task.item.kind],
      }
    case "order":
      return {
        icon: ClipboardListIcon,
        title: "Chỉ định chưa có kỹ thuật viên",
        detail: skillLabels[task.item.skill],
      }
    case "assessment":
      return {
        icon: ClipboardCheckIcon,
        title: "Lượng giá cần làm",
        detail: skillLabels[task.item.skill],
      }
    case "proposal":
      return {
        icon: MessageSquareTextIcon,
        title:
          task.item.kind === "clinical_stage"
            ? "Đề nghị đổi giai đoạn"
            : "Đề nghị đổi lộ trình",
        detail: `Từ ${task.item.sent_by.full_name}`,
      }
    case "handover":
      return {
        icon: NotebookPenIcon,
        title: "Bàn giao cần viết",
        detail: `Cho ${task.item.to.full_name}`,
      }
    case "doctor_change":
      return {
        icon: UserRoundCogIcon,
        title: "Đổi bác sĩ chính",
        detail: `${task.item.from.full_name} → ${task.item.to.full_name}`,
      }
    case "draft":
      return {
        icon: FileClockIcon,
        title: "Lộ trình chờ duyệt",
        detail: `Phiên bản ${versionWithName(task.item)}`,
      }
    case "clinic_consent":
      return {
        icon: ScaleIcon,
        title: "Cần bạn quyết định điều trị thay người bệnh",
        detail: `Lộ trình phiên bản ${versionWithName(task.item)}`,
      }
    case "stage":
      return {
        icon: ActivityIcon,
        title: "Giai đoạn chờ xác nhận",
        detail: `${stageLabels[task.item.clinical_stage]}, từ ${task.item.proposed_by.full_name}`,
      }
    case "time_stage":
      return {
        icon: ActivityIcon,
        title: "Giai đoạn theo thời gian chờ xác nhận",
        detail: `${timeStageLabels[task.item.time_stage]}, từ ${task.item.proposed_by.full_name}`,
      }
    case "closure":
      return {
        icon: DoorOpenIcon,
        title: "Đợt điều trị chờ đóng",
        detail: closeReasonLabels[task.item.reason],
      }
    case "complaint":
      return {
        icon: MessageSquareWarningIcon,
        title: "Khiếu nại cần trả lời",
        detail: `Nhận ngày ${formatShortDay(task.item.received_on)}`,
      }
    case "data_request":
      return {
        icon: DatabaseIcon,
        title: "Yêu cầu về dữ liệu cần xử lý",
        detail: `Nhận ngày ${formatShortDay(task.item.received_on)}`,
      }
    case "breach":
      return {
        icon: ShieldAlertIcon,
        title: task.item.is_attack ? "Lộ dữ liệu (tấn công)" : "Lộ dữ liệu",
        detail: `Người báo cáo: ${task.item.reported_by.full_name}`,
      }
  }
}
