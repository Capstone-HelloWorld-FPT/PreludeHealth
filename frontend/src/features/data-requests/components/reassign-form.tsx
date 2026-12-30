import { useState } from "react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Choice, StepForm, TextField } from "@/features/home"
import type { DataRequestAbout, DataRequestHandler } from "@/features/home"

import { useStep } from "./data-request-actions"
import type { StepProps } from "./data-request-actions"
import { partsOf } from "./parts"

export function ReassignForm(props: StepProps) {
  const { request } = props
  const step = useStep(props, "handler", "Đã chuyển yêu cầu.")
  const [about, setAbout] = useState<DataRequestAbout>(request.about)
  const [deskHandler, setDeskHandler] = useState<"reception" | "admin">(
    request.handler === "admin" ? "admin" : "reception"
  )
  const [reason, setReason] = useState("")

  const isReadByRequester = request.details?.can_tell_in_app ?? true
  const reasonHint = isReadByRequester
    ? "Người yêu cầu đọc được lý do này. Hãy viết để họ hiểu."
    : "Người yêu cầu không xem được lý do này trong ứng dụng."
  const handler: DataRequestHandler =
    about === "clinical" ? "main_doctor" : deskHandler
  const isUnchanged = about === request.about && handler === request.handler
  const opensToDesk = request.about === "clinical" && about !== "clinical"
  const refusal = isUnchanged
    ? "Hãy chọn người khác với người đang xử lý."
    : undefined

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Chuyển yêu cầu"
      onSubmit={() => step.send({ about, handler, reason })}
    >
      <Choice
        label="Yêu cầu này về phần dữ liệu nào?"
        options={partsOf(request.subject)}
        value={about}
        refusal={about === "clinical" ? refusal : undefined}
        onChange={setAbout}
      />
      {about === "clinical" ? (
        <p className="px-3 text-sm text-muted-foreground">
          Dữ liệu chuyên môn do bác sĩ chính của người bệnh xử lý.
        </p>
      ) : (
        <Choice
          label="Người xử lý"
          options={{ reception: "Lễ tân", admin: "Quản trị" }}
          value={deskHandler}
          refusal={refusal}
          onChange={setDeskHandler}
        />
      )}
      <TextField
        label="Lý do chuyển"
        hint={reasonHint}
        required
        error="Hãy nhập lý do chuyển."
        value={reason}
        onChange={setReason}
      />
      {opensToDesk && (
        <Alert variant="destructive">
          <AlertDescription>
            Sau khi chuyển, lễ tân và Quản trị đọc được nội dung.
          </AlertDescription>
        </Alert>
      )}
    </StepForm>
  )
}
