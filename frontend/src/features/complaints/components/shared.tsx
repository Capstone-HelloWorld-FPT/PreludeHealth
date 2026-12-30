import { Choice, GroupNote } from "@/features/home"
import type { ComplaintCategory } from "@/features/home"

import type { Calendar } from "../api/complaints"
import { categoryDescriptions } from "./complaint-words"

export type YesNo = "yes" | "no"

export const yesNoLabels: Record<YesNo, string> = { no: "Không", yes: "Có" }

const examplesFor = (who: string): Record<ComplaintCategory, string> => ({
  clinical: `Ví dụ: bác sĩ khám qua loa, bài tập làm ${who} đau hơn, kỹ thuật viên hướng dẫn không kỹ.`,
  administrative:
    "Ví dụ: chờ quá lâu, bị đổi lịch không báo, thu sai tiền, thái độ ở quầy, không đăng nhập được.",
})

export function CategoryFields({
  isForStaff = false,
  category,
  aboutHead,
  categoryRefusal,
  onCategory,
  onAboutHead,
}: {
  isForStaff?: boolean
  category: ComplaintCategory | null
  aboutHead: YesNo | null
  categoryRefusal?: string
  onCategory: (category: ComplaintCategory) => void
  onAboutHead: (aboutHead: YesNo) => void
}) {
  const examples = examplesFor(isForStaff ? "người bệnh" : "bạn")

  return (
    <div className="space-y-2">
      <Choice
        label="Loại khiếu nại"
        required
        name="category"
        error="Hãy chọn loại khiếu nại."
        refusal={categoryRefusal}
        isStacked
        options={categoryDescriptions}
        value={category}
        onChange={onCategory}
      />
      <p aria-live="polite" className="px-3 text-xs text-muted-foreground">
        {category && examples[category]}
      </p>
      <Choice
        label="Đây có phải khiếu nại về chính Trưởng khoa không?"
        required
        name="about-head"
        error="Hãy chọn Có hoặc Không."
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
