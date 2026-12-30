import { useId, useState } from "react"

import { Checkbox } from "@/components/ui/checkbox"
import { Input } from "@/components/ui/input"
import {
  Choice,
  Labelled,
  StepForm,
  TextField,
  addDays,
  clinicToday,
  useChange,
  useToldVia,
} from "@/features/home"
import type {
  DataRequest,
  DataRequestAction,
  DataRequestHandler,
  DataRequestOutcome,
} from "@/features/home"

import { outcomeLabels } from "./data-request-details"
import { ReassignForm } from "./reassign-form"

export type StepProps = {
  request: DataRequest
  onDone: () => void
}

export function ActionForm({
  action,
  ...props
}: StepProps & { action: DataRequestAction }) {
  switch (action) {
    case "acknowledge":
      return <AcknowledgeForm {...props} />
    case "answer":
      return <AnswerForm {...props} />
    case "extend":
      return <ExtendForm {...props} />
    case "reassign":
      return <ReassignForm {...props} />
  }
}

export function useStep(
  { request, onDone }: StepProps,
  step: "acknowledgement" | "handler" | "extension" | "answer",
  success: string
) {
  const change = useChange({ success, onDone })
  return {
    ...change,
    send: (body: Record<string, unknown>) =>
      change.mutate({
        method: "PUT",
        path: `/api/data-requests/${request.id}/${step}`,
        body,
      }),
  }
}

function useToldRequester(
  label: string,
  news: "answer" | "date" | "plan",
  { details, channel }: DataRequest
) {
  return useToldVia({
    label,
    canTellInApp: details ? details.can_tell_in_app : channel === "app",
    news,
    person: "người yêu cầu",
  })
}

function AcknowledgeForm(props: StepProps) {
  const { request } = props
  const step = useStep(props, "acknowledgement", "Đã lưu cách xử lý.")
  const toldVia = useToldRequester(
    "Bạn báo cách xử lý cho người yêu cầu bằng cách nào?",
    "plan",
    request
  )
  const isClinical = request.about === "clinical"
  const [plan, setPlan] = useState(request.details?.plan ?? "")
  const [handler, setHandler] = useState<DataRequestHandler>(request.handler)
  const [needsOutsideParty, setNeedsOutsideParty] = useState(
    request.needs_outside_party
  )

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Lưu cách xử lý"
      onSubmit={() =>
        step.send({
          plan: request.details ? plan : undefined,
          handler,
          needs_outside_party: needsOutsideParty,
          told_via: toldVia.value,
        })
      }
    >
      {request.details ? (
        <TextField
          label="Phòng khám sẽ xử lý yêu cầu này thế nào?"
          hint="Người yêu cầu đọc được."
          required
          error="Hãy ghi phòng khám sẽ xử lý thế nào."
          value={plan}
          onChange={setPlan}
        />
      ) : (
        <p>
          Bạn không đọc được nội dung, nên người yêu cầu chỉ nhận một câu báo
          rằng bác sĩ sẽ xử lý trong hạn.
        </p>
      )}
      {!isClinical && (
        <Choice
          label="Người xử lý"
          options={{ reception: "Lễ tân", admin: "Quản trị" }}
          value={handler as "reception" | "admin"}
          onChange={setHandler}
        />
      )}
      <label className="flex cursor-pointer items-center gap-3 px-3 text-sm">
        <Checkbox
          checked={needsOutsideParty}
          disabled={request.needs_outside_party}
          onCheckedChange={setNeedsOutsideParty}
        />
        Cần đơn vị bên ngoài cùng xử lý (luật cho thêm ngày làm)
      </label>
      {toldVia.field}
    </StepForm>
  )
}

function ExtendForm(props: StepProps) {
  const { request } = props
  const step = useStep(props, "extension", "Đã hẹn ngày làm xong mới.")
  const toldVia = useToldRequester(
    "Bạn báo ngày mới cho người yêu cầu bằng cách nào?",
    "date",
    request
  )
  const [reason, setReason] = useState("")
  const [newDueOn, setNewDueOn] = useState("")
  const dateId = useId()
  const afterDue = addDays(request.due_on, 1)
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
        label="Ngày làm xong mới"
        htmlFor={dateId}
        hint="Mỗi yêu cầu chỉ được hẹn lại một lần."
        error="Hãy chọn một ngày sau hạn hiện tại, trong khoảng lịch cho phép."
      >
        <Input
          id={dateId}
          type="date"
          required
          min={afterDue > today ? afterDue : today}
          max={request.extendable_until ?? undefined}
          value={newDueOn}
          onChange={(event) => setNewDueOn(event.target.value)}
        />
      </Labelled>
      <TextField
        label="Lý do chưa làm xong kịp"
        hint="Người yêu cầu đọc được lý do này."
        required
        error="Hãy nhập lý do chưa làm xong kịp."
        value={reason}
        onChange={setReason}
      />
      {toldVia.field}
    </StepForm>
  )
}

function AnswerForm(props: StepProps) {
  const { request } = props
  const step = useStep(props, "answer", "Đã ghi câu trả lời.")
  const toldVia = useToldRequester(
    "Bạn trả lời người yêu cầu bằng cách nào?",
    "answer",
    request
  )
  const isErasure = request.kind === "erase"
  const [outcome, setOutcome] = useState<DataRequestOutcome | null>(null)
  const [answer, setAnswer] = useState("")
  const [erasesAvatar, setErasesAvatar] = useState(false)
  const { done, ...outcomesOfErasure } = outcomeLabels
  const outcomes = (
    isErasure ? outcomesOfErasure : outcomeLabels
  ) as typeof outcomeLabels
  const mayErase =
    outcome !== "refused" && request.details?.erasable.includes("avatar")

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Gửi câu trả lời"
      onSubmit={() =>
        step.send({
          outcome,
          answer,
          told_via: toldVia.value,
          erase: mayErase && erasesAvatar ? ["avatar"] : undefined,
        })
      }
    >
      <Choice
        label="Kết quả"
        required
        name="outcome"
        error="Hãy chọn kết quả."
        options={outcomes}
        value={outcome}
        onChange={setOutcome}
      />
      {mayErase && (
        <label className="flex cursor-pointer items-center gap-3 px-3 text-sm">
          <Checkbox checked={erasesAvatar} onCheckedChange={setErasesAvatar} />
          Xóa ảnh đại diện khi gửi (không khôi phục được)
        </label>
      )}
      <TextField
        label="Câu trả lời"
        hint="Câu trả lời đã gửi thì không sửa được."
        required
        error="Hãy nhập câu trả lời."
        value={answer}
        onChange={setAnswer}
      />
      {toldVia.field}
    </StepForm>
  )
}
