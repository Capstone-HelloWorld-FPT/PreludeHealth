import { useState } from "react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { StepForm, TextField } from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import { useStep } from "./complaint-actions"
import type { StepProps } from "./complaint-actions"
import { CategoryFields } from "./shared"
import type { YesNo } from "./shared"

export function RerouteForm(props: StepProps) {
  const { complaint } = props
  const wasAboutHead = complaint.details?.is_about_head ?? false
  const step = useStep(props, "routing", "Đã đổi loại khiếu nại.")
  const [category, setCategory] = useState<ComplaintCategory>(
    complaint.category
  )
  const [aboutHead, setAboutHead] = useState<YesNo>(wasAboutHead ? "yes" : "no")
  const [reason, setReason] = useState("")

  const reasonHint =
    complaint.channel === "app"
      ? "Người gửi đọc được lý do này. Hãy viết để họ hiểu."
      : "Người gửi không xem được lý do này trong ứng dụng."
  const isAboutHead = aboutHead === "yes"
  const isUnchanged =
    category === complaint.category && isAboutHead === wasAboutHead
  const opensToDesk =
    !isUnchanged && !isAboutHead && category === "administrative"
  const opensToHead = wasAboutHead && !isAboutHead && category === "clinical"

  return (
    <StepForm
      error={step.error}
      isDisabled={step.isPending}
      submit="Đổi loại"
      onSubmit={() =>
        step.send({ category, is_about_head: isAboutHead, reason })
      }
    >
      <CategoryFields
        isForStaff
        category={category}
        aboutHead={aboutHead}
        categoryRefusal={
          isUnchanged ? "Hãy chọn loại khác với loại hiện tại." : undefined
        }
        onCategory={setCategory}
        onAboutHead={setAboutHead}
      />
      <TextField
        label="Lý do đổi loại"
        hint={reasonHint}
        required
        error="Hãy nhập lý do đổi loại."
        value={reason}
        onChange={setReason}
      />
      {(opensToDesk || opensToHead) && (
        <Alert variant="destructive">
          <AlertDescription>
            {opensToDesk
              ? "Sau khi đổi, Lễ tân và Quản trị đọc được nội dung."
              : "Sau khi đổi, Trưởng khoa đọc được nội dung."}
          </AlertDescription>
        </Alert>
      )}
    </StepForm>
  )
}
