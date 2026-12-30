import { Choice, GroupNote, complaintCategoryLabels } from "@/features/home"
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
    <div className="space-y-2">
      <Choice
        label="Loại khiếu nại"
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
        label="Đây có phải khiếu nại về chính Trưởng khoa không?"
        required
        options={yesNoLabels}
        value={aboutHead}
        onChange={onAboutHead}
      />
      <p className="px-3 text-xs text-muted-foreground">
        Nếu có, Trưởng khoa không đọc được khiếu nại này và người khác sẽ trả
        lời.
      </p>
    </div>
  )
}

export function CalendarNote({ calendar }: { calendar?: Calendar }) {
  if (!calendar || calendar === "clinic") return null
  return (
    <GroupNote>
      {calendar === "none"
        ? "Các hạn ở đây chưa trừ ngày nghỉ của phòng khám."
        : "Các hạn ở đây tính theo lịch nghỉ mẫu, chưa phải lịch nghỉ thật của phòng khám."}
    </GroupNote>
  )
}
