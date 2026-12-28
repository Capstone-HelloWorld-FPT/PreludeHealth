import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

import { formatBirthDate } from "../../clinic-time"
import type { Task } from "../../types"
import { AlertForm } from "./alert-form"
import { BreachForm } from "./breach-form"
import { CallForm } from "./call-form"
import { ClosureDecision } from "./closure-decision"
import { ChangeDecision, HandoverForm } from "./doctor-change-forms"
import { DraftDecision } from "./draft-decision"
import { AssignForm } from "./assign-form"
import { ProposalDecision } from "./proposal-decision"
import { StageDecision } from "./stage-decision"

const titles: Record<Task["kind"], string> = {
  alert: "Somebody feels unwell",
  call: "Phone call",
  order: "Assign a therapist",
  proposal: "Therapist's proposal",
  handover: "Write the handover",
  doctor_change: "Change of main doctor",
  draft: "Approve the roadmap",
  stage: "Confirm the clinical stage",
  breach: "Follow up a data breach",
  closure: "End this treatment?",
}

export function TaskDialog({
  task,
  onClose,
}: {
  task: Task
  onClose: () => void
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{titles[task.kind]}</DialogTitle>
          <DialogDescription>
            {task.kind === "breach" ? (
              task.item.data_kinds
            ) : (
              <>
                {task.item.patient.full_name}
                {task.item.patient.date_of_birth &&
                  `, born ${formatBirthDate(task.item.patient.date_of_birth)}`}
              </>
            )}
          </DialogDescription>
        </DialogHeader>
        <TaskForm task={task} onDone={onClose} />
      </DialogContent>
    </Dialog>
  )
}

function TaskForm({ task, onDone }: { task: Task; onDone: () => void }) {
  switch (task.kind) {
    case "alert":
      return <AlertForm alert={task.item} onDone={onDone} />
    case "call":
      return <CallForm call={task.item} onDone={onDone} />
    case "order":
      return <AssignForm order={task.item} onDone={onDone} />
    case "proposal":
      return <ProposalDecision proposal={task.item} onDone={onDone} />
    case "handover":
      return <HandoverForm change={task.item} onDone={onDone} />
    case "doctor_change":
      return <ChangeDecision change={task.item} onDone={onDone} />
    case "draft":
      return <DraftDecision draft={task.item} onDone={onDone} />
    case "stage":
      return <StageDecision stage={task.item} onDone={onDone} />
    case "breach":
      return <BreachForm breach={task.item} onDone={onDone} />
    case "closure":
      return <ClosureDecision closure={task.item} onDone={onDone} />
  }
}
