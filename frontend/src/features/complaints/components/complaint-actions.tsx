import { useId, useState } from "react"

import { Input } from "@/components/ui/input"
import {
  Choice,
  Labelled,
  StepForm,
  TextField,
  ToldNote,
  addDays,
  clinicToday,
  toldNote,
  useChange,
  useToldVia,
} from "@/features/home"
import type { Complaint, ComplaintAction } from "@/features/home"

import { RerouteForm } from "./reroute-form"

export type StepProps = {
  complaint: Complaint
  onDone: () => void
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

function AcknowledgeForm(props: StepProps) {
  const step = useStep(props, "acknowledgement", "Đã ghi là đã báo người gửi.")
  const wanted = props.complaint.details?.wanted_via
  const [toldVia, setToldVia] = useState<"phone" | "paper">(
    wanted === "paper" ? "paper" : "phone"
  )

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Xác nhận đã báo"
      onSubmit={() => step.send({ told_via: toldVia })}
    >
      <Choice
        label="Bạn đã báo người gửi bằng cách nào?"
        options={{ phone: "Gọi điện thoại", paper: "Bằng văn bản" }}
        value={toldVia}
        onChange={setToldVia}
      />
      <ToldNote>{toldNote(toldVia, "receipt", "người gửi", false)}</ToldNote>
    </StepForm>
  )
}

function AnswerForm(props: StepProps) {
  const isByLetter = props.complaint.needs_paper_answer
  const step = useStep(props, "answer", "Đã ghi câu trả lời.")
  const canTellInApp = props.complaint.details?.can_tell_in_app ?? false
  const wanted = props.complaint.details?.wanted_via
  const toldVia = useToldVia({
    label: "Bạn trả lời người gửi bằng cách nào?",
    canTellInApp,
    news: "answer",
    person: "người gửi",
    wanted,
  })
  const [answer, setAnswer] = useState("")
  const [reason, setReason] = useState("")
  const isAnotherWay = !isByLetter && wanted && wanted !== toldVia.value
  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit={isByLetter ? "Xác nhận đã gửi thư" : "Gửi câu trả lời"}
      onSubmit={() =>
        step.send(
          isByLetter
            ? { told_via: "paper" }
            : {
                answer,
                told_via: toldVia.value,
                other_via_reason: isAnotherWay ? reason : undefined,
              }
        )
      }
    >
      {isByLetter ? (
        <p>Hãy gửi thư cho người khiếu nại trước, rồi mới xác nhận ở đây.</p>
      ) : (
        <>
          <TextField
            label="Câu trả lời"
            hint="Câu trả lời đã gửi thì không sửa được."
            required
            error="Hãy nhập câu trả lời."
            value={answer}
            onChange={setAnswer}
          />
          {toldVia.field}
          {isAnotherWay && (
            <TextField
              label="Vì sao không trả lời theo cách người gửi chọn?"
              hint={
                canTellInApp
                  ? "Người gửi đọc được lý do này."
                  : "Lý do được lưu cùng khiếu nại."
              }
              required
              error="Hãy nhập lý do."
              value={reason}
              onChange={setReason}
            />
          )}
        </>
      )}
    </StepForm>
  )
}

function ExtendForm(props: StepProps) {
  const { complaint } = props
  const step = useStep(props, "extension", "Đã hẹn ngày trả lời mới.")
  const toldVia = useToldVia({
    label: "Bạn báo ngày mới cho người gửi bằng cách nào?",
    canTellInApp: complaint.details?.can_tell_in_app ?? false,
    news: "date",
    person: "người gửi",
    wanted: complaint.details?.wanted_via,
  })
  const [reason, setReason] = useState("")
  const [newDueOn, setNewDueOn] = useState("")
  const dateId = useId()
  const due = complaint.extended_due_on ?? complaint.answer_due_on
  const afterDue = addDays(due, 1)
  const today = clinicToday()

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Lưu ngày hẹn mới"
      onSubmit={() =>
        step.send({ reason, new_due_on: newDueOn, told_via: toldVia.value })
      }
    >
      <Labelled
        label="Ngày trả lời mới"
        htmlFor={dateId}
        error="Hãy chọn một ngày sau hạn hiện tại."
      >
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
        label="Lý do chưa trả lời kịp"
        hint="Người gửi đọc được lý do này."
        required
        error="Hãy nhập lý do chưa trả lời kịp."
        value={reason}
        onChange={setReason}
      />
      {toldVia.field}
    </StepForm>
  )
}
