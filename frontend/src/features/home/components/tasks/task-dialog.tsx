import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"

import { formatBirthDate } from "../../clinic-time"
import type { DialogTask } from "../../types"
import { AlertForm } from "./alert-form"
import { BreachForm } from "./breach-form"
import { CallForm } from "./call-form"
import { ClinicConsentForm } from "./clinic-consent-form"
import { ClosureDecision } from "./closure-decision"
import { ChangeDecision, HandoverForm } from "./doctor-change-forms"
import { DraftDecision } from "./draft-decision"
import { AssignForm } from "./assign-form"
import { ProposalDecision } from "./proposal-decision"
import { StageDecision } from "./stage-decision"

const titles: Record<DialogTask["kind"], string> = {
  alert: "Người bệnh thấy không ổn",
  call: "Cuộc gọi cần thực hiện",
  order: "Phân công kỹ thuật viên",
  proposal: "Đề nghị của kỹ thuật viên",
  handover: "Viết bàn giao",
  doctor_change: "Đổi bác sĩ chính",
  draft: "Duyệt lộ trình",
  clinic_consent: "Quyết định điều trị thay người bệnh",
  stage: "Xác nhận giai đoạn lâm sàng",
  time_stage: "Xác nhận giai đoạn theo thời gian",
  breach: "Theo dõi vụ lộ dữ liệu",
  closure: "Đóng đợt điều trị này?",
}

export function TaskDialog({
  task,
  onClose,
}: {
  task: DialogTask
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
                  `, sinh ${formatBirthDate(task.item.patient.date_of_birth)}`}
              </>
            )}
          </DialogDescription>
        </DialogHeader>
        <TaskForm task={task} onDone={onClose} />
      </DialogContent>
    </Dialog>
  )
}

function TaskForm({ task, onDone }: { task: DialogTask; onDone: () => void }) {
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
    case "clinic_consent":
      return <ClinicConsentForm consent={task.item} onDone={onDone} />
    case "stage":
    case "time_stage":
      return <StageDecision stage={task.item} onDone={onDone} />
    case "breach":
      return <BreachForm breach={task.item} onDone={onDone} />
    case "closure":
      return <ClosureDecision closure={task.item} onDone={onDone} />
  }
}
