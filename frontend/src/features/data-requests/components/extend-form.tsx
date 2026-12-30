import { useId, useState } from "react"

import { Input } from "@/components/ui/input"
import {
  DialogSection,
  Labelled,
  StepForm,
  TextField,
  addDays,
  clinicToday,
  formatShortDay,
} from "@/features/home"

import { useStep, useToldRequester } from "./data-request-actions"
import type { StepProps } from "./data-request-actions"

export function ExtendForm(props: StepProps) {
  const { request } = props
  const step = useStep(props, "extension", "Đã dời hạn làm xong.")
  const toldVia = useToldRequester(
    "Người yêu cầu nhận tin qua",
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
      submit="Lưu hạn mới"
      onSubmit={() =>
        step.send({ reason, new_due_on: newDueOn, told_via: toldVia.value })
      }
    >
      <DialogSection title="Dời hạn làm xong">
        <p className="text-muted-foreground">
          Dùng khi không kịp làm xong trước ngày{" "}
          {formatShortDay(request.due_on)}. Chỉ dời được một lần, và phải báo lý
          do cho người gửi.
        </p>
      </DialogSection>
      <Labelled
        label="Hạn làm xong mới"
        htmlFor={dateId}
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
