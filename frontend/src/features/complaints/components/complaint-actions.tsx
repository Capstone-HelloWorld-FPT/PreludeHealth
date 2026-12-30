import { useId, useState } from "react"
import type { FormEvent, ReactNode } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import {
  Choice,
  FormError,
  Labelled,
  TextField,
  addDays,
  clinicToday,
  useChange,
} from "@/features/home"
import type { Complaint, ComplaintAction, ToldVia } from "@/features/home"

import { toldViaLabels } from "./complaint-details"
import { RerouteForm } from "./reroute-form"

export type StepProps = {
  complaint: Complaint
  onDone: () => void
  onBack: () => void
}

export function ActionForm({
  action,
  ...props
}: StepProps & { action: ComplaintAction }) {
  switch (action) {
    case "acknowledge":
      return <AcknowledgeForm {...props} />
    case "answer":
      return <AnswerForm {...props} />
    case "extend":
      return <ExtendForm {...props} />
    case "reroute":
      return <RerouteForm {...props} />
  }
}

export function useStep(
  { complaint, onDone }: StepProps,
  step: "acknowledgement" | "routing" | "extension" | "answer",
  success: string
) {
  const change = useChange({ success, onDone })
  return {
    ...change,
    send: (body: Record<string, unknown>) =>
      change.mutate({
        method: "PUT",
        path: `/api/complaints/${complaint.id}/${step}`,
        body,
      }),
  }
}

export function StepForm({
  error,
  isDisabled,
  submit,
  onBack,
  onSubmit,
  children,
}: {
  error: unknown
  isDisabled: boolean
  submit: string
  onBack: () => void
  onSubmit: () => void
  children: ReactNode
}) {
  const send = (event: FormEvent) => {
    event.preventDefault()
    onSubmit()
  }
  return (
    <form className="space-y-3" onSubmit={send}>
      {children}
      <FormError error={error} />
      <DialogFooter>
        <Button type="button" variant="ghost" onClick={onBack}>
          Quay lại
        </Button>
        <Button type="submit" disabled={isDisabled}>
          {submit}
        </Button>
      </DialogFooter>
    </form>
  )
}

function useToldVia(label: string, { details }: Complaint) {
  const canTellInApp = details?.can_tell_in_app ?? false
  const [value, setValue] = useState<ToldVia>(canTellInApp ? "app" : "phone")
  const { app, ...elsewhere } = toldViaLabels
  const field = (
    <Choice
      label={label}
      options={
        (canTellInApp ? toldViaLabels : elsewhere) as typeof toldViaLabels
      }
      value={value}
      onChange={setValue}
    />
  )
  return { value, field }
}

function AcknowledgeForm(props: StepProps) {
  const step = useStep(props, "acknowledgement", "Đã ghi là đã báo người gửi.")
  const [toldVia, setToldVia] = useState<"phone" | "paper">("phone")

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Ghi đã báo"
      onBack={props.onBack}
      onSubmit={() => step.send({ told_via: toldVia })}
    >
      <Choice
        label="Đã báo người gửi qua"
        options={{ phone: "Điện thoại", paper: "Bằng giấy" }}
        value={toldVia}
        onChange={setToldVia}
      />
    </StepForm>
  )
}

function AnswerForm(props: StepProps) {
  const isByLetter = props.complaint.needs_paper_answer
  const step = useStep(props, "answer", "Đã ghi câu trả lời.")
  const toldVia = useToldVia("Trả lời khiếu nại qua", props.complaint)
  const [answer, setAnswer] = useState("")

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending || (!isByLetter && !answer.trim())}
      submit={isByLetter ? "Xác nhận đã gửi thư" : "Gửi câu trả lời"}
      onBack={props.onBack}
      onSubmit={() =>
        step.send(
          isByLetter
            ? { told_via: "paper" }
            : { answer, told_via: toldVia.value }
        )
      }
    >
      {isByLetter ? (
        <p>Chỉ ghi sau khi thư đã được gửi cho người khiếu nại.</p>
      ) : (
        <>
          <TextField
            label="Câu trả lời"
            hint="Đã gửi thì không sửa được."
            required
            value={answer}
            onChange={setAnswer}
          />
          {toldVia.field}
        </>
      )}
    </StepForm>
  )
}

function ExtendForm(props: StepProps) {
  const { complaint } = props
  const step = useStep(props, "extension", "Đã hẹn ngày trả lời mới.")
  const toldVia = useToldVia("Báo ngày trả lời mới qua", complaint)
  const [reason, setReason] = useState("")
  const [newDueOn, setNewDueOn] = useState("")
  const dateId = useId()
  const due = complaint.extended_due_on ?? complaint.answer_due_on
  const afterDue = addDays(due, 1)
  const today = clinicToday()

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending || !reason.trim() || !newDueOn}
      submit="Gia hạn"
      onBack={props.onBack}
      onSubmit={() =>
        step.send({ reason, new_due_on: newDueOn, told_via: toldVia.value })
      }
    >
      <Labelled label="Ngày trả lời mới" htmlFor={dateId}>
        <Input
          id={dateId}
          type="date"
          required
          min={afterDue > today ? afterDue : today}
          value={newDueOn}
          onChange={(event) => setNewDueOn(event.target.value)}
        />
      </Labelled>
      <TextField
        label="Lý do"
        hint="Người gửi đọc được lý do này."
        required
        value={reason}
        onChange={setReason}
      />
      {toldVia.field}
    </StepForm>
  )
}
