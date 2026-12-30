import { Button } from "@/components/ui/button"
import {
  Choice,
  GroupNote,
  complaintCategoryLabels,
  errorMessage,
} from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import type { Calendar } from "../api/complaints"

export type YesNo = "yes" | "no"

export const yesNoLabels: Record<YesNo, string> = { no: "Không", yes: "Có" }

export function CategoryFields({
  category,
  aboutHead,
  onCategory,
  onAboutHead,
}: {
  category: ComplaintCategory | null
  aboutHead: YesNo | null
  onCategory: (category: ComplaintCategory) => void
  onAboutHead: (aboutHead: YesNo) => void
}) {
  return (
    <div>
      <Choice
        label="Loại"
        required
        options={complaintCategoryLabels}
        value={category}
        onChange={onCategory}
      />
      <p className="px-3 text-xs text-muted-foreground">
        Chuyên môn: việc khám, điều trị và tập luyện. Hành chính: lịch hẹn, thủ
        tục, chi phí và cách đón tiếp.
      </p>
      <Choice
        label="Khiếu nại này có liên quan tới Trưởng khoa không?"
        required
        options={yesNoLabels}
        value={aboutHead}
        onChange={onAboutHead}
      />
    </div>
  )
}

export function CalendarNote({ calendar }: { calendar?: Calendar }) {
  if (!calendar || calendar === "clinic") return null
  return (
    <GroupNote>
      {calendar === "none"
        ? "Hạn chưa trừ ngày nghỉ."
        : "Hạn đang tính theo ngày nghỉ mẫu."}
    </GroupNote>
  )
}

export function LoadFailure({
  error,
  onRetry,
}: {
  error: unknown
  onRetry: () => void
}) {
  return (
    <GroupNote
      isAlert
      action={
        <Button variant="outline" size="sm" onClick={onRetry}>
          Thử lại
        </Button>
      }
    >
      {errorMessage(error)}
    </GroupNote>
  )
}
