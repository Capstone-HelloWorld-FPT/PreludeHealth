import { useState } from "react"
import {
  ActivityIcon,
  ClipboardListIcon,
  DoorOpenIcon,
  FileClockIcon,
  HeartPulseIcon,
  MessageSquareTextIcon,
  NotebookPenIcon,
  PhoneIcon,
  ShieldAlertIcon,
  UserRoundCogIcon,
} from "lucide-react"
import type { LucideIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

import { formatAge, formatMoment } from "../../clinic-time"
import { useNow } from "../../hooks/use-now"
import { nextDeadline } from "../../hooks/use-tasks"
import type { Tasks } from "../../hooks/use-tasks"
import {
  callLabels,
  closeReasonLabels,
  skillLabels,
  stageLabels,
  symptomLabels,
} from "../../labels"
import type { Task } from "../../types"
import { Group, GroupNote } from "../group"
import { TaskDialog } from "./task-dialog"

const SHOWN = 6

/** What waits for the account, one line each. A line opens its form. */
export function TaskList({
  tasks: { tasks, isLoading, failed, retry, hidesLogged },
  onShowLogged,
}: {
  tasks: Tasks
  onShowLogged: () => void
}) {
  const [showsAll, setShowsAll] = useState(false)
  const [open, setOpen] = useState<Task | null>(null)
  // A count that leaves something out would mislead.
  const isComplete = !isLoading && !hidesLogged && failed.length === 0

  return (
    <Group
      title="Needs you"
      count={isComplete ? tasks.length : undefined}
      actions={
        tasks.length > SHOWN && (
          <Button
            variant="ghost"
            size="sm"
            onClick={() => setShowsAll(!showsAll)}
          >
            {showsAll ? "Show fewer" : `Show all ${tasks.length}`}
          </Button>
        )
      }
    >
      {failed.length > 0 && (
        <GroupNote
          isAlert
          action={
            <Button variant="outline" size="sm" onClick={retry}>
              Try again
            </Button>
          }
        >
          Couldn&apos;t load {failed.join(", ")}. Something may be waiting
          there.
        </GroupNote>
      )}
      {hidesLogged && (
        <GroupNote
          action={
            <Button variant="outline" size="sm" onClick={onShowLogged}>
              Show them
            </Button>
          }
        >
          Orders, proposals, doctor changes and treatments to end aren&apos;t
          shown. Opening them is recorded in the audit log.
        </GroupNote>
      )}
      {tasks.length > 0 ? (
        <ul>
          {(showsAll ? tasks : tasks.slice(0, SHOWN)).map((task) => (
            <TaskRow
              key={`${task.kind}-${task.id}`}
              task={task}
              onOpen={() => setOpen(task)}
            />
          ))}
        </ul>
      ) : isLoading ? (
        <div className="space-y-2 px-3 py-3" aria-hidden>
          <Skeleton className="h-6 w-2/3" />
          <Skeleton className="h-6 w-1/2" />
        </div>
      ) : (
        isComplete && <GroupNote>Nothing needs you right now.</GroupNote>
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

function TaskRow({ task, onOpen }: { task: Task; onOpen: () => void }) {
  const now = useNow()
  const { icon: Icon, title, detail } = describe(task)
  const due = task.kind === "breach" ? nextDeadline(task.item) : null
  const isLate = due !== null && Date.parse(due) < now

  return (
    <li>
      <button
        type="button"
        className="flex min-h-11 w-full items-center gap-3 rounded-lg px-3 py-1.5 text-left text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50"
        onClick={onOpen}
      >
        <Icon
          aria-hidden
          className={cn(
            "size-4 shrink-0 text-muted-foreground",
            (task.kind === "breach" || task.kind === "alert") &&
              "text-destructive"
          )}
        />
        <span className="min-w-0 flex-1 sm:flex sm:items-baseline sm:gap-3">
          <span className="block truncate font-medium sm:shrink-0">
            {title}
          </span>
          <span className="block truncate text-muted-foreground">
            {task.kind === "breach"
              ? task.item.data_kinds
              : task.item.patient.full_name}
            {" · "}
            {detail}
          </span>
        </span>
        <span
          className={cn(
            "shrink-0 text-xs text-muted-foreground",
            isLate && "font-medium text-destructive"
          )}
        >
          {due
            ? `${isLate ? "Was due" : "Due"} ${formatMoment(due)}`
            : formatAge(task.since)}
        </span>
      </button>
    </li>
  )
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
        title: task.item.level === "urgent" ? "Unwell, urgent" : "Unwell",
        detail: task.item.symptoms.map((it) => symptomLabels[it]).join(", "),
      }
    case "call":
      return {
        icon: PhoneIcon,
        title: "Phone call",
        detail: callLabels[task.item.kind],
      }
    case "order":
      return {
        icon: ClipboardListIcon,
        title: "Order without a therapist",
        detail: skillLabels[task.item.skill],
      }
    case "proposal":
      return {
        icon: MessageSquareTextIcon,
        title:
          task.item.kind === "clinical_stage"
            ? "Stage proposal"
            : "Roadmap proposal",
        detail: `From ${task.item.sent_by.full_name}`,
      }
    case "handover":
      return {
        icon: NotebookPenIcon,
        title: "Handover to write",
        detail: `For ${task.item.to.full_name}`,
      }
    case "doctor_change":
      return {
        icon: UserRoundCogIcon,
        title: "Main doctor change",
        detail: `${task.item.from.full_name} → ${task.item.to.full_name}`,
      }
    case "draft":
      return {
        icon: FileClockIcon,
        title: "Roadmap to approve",
        detail: `Version ${task.item.version_no}`,
      }
    case "stage":
      return {
        icon: ActivityIcon,
        title: "Stage to confirm",
        detail: `${stageLabels[task.item.clinical_stage]}, from ${task.item.proposed_by.full_name}`,
      }
    case "closure":
      return {
        icon: DoorOpenIcon,
        title: "Treatment to end",
        detail: closeReasonLabels[task.item.reason],
      }
    case "breach":
      return {
        icon: ShieldAlertIcon,
        title: task.item.is_attack ? "Data breach (attack)" : "Data breach",
        detail: `Reported by ${task.item.reported_by.full_name}`,
      }
  }
}
