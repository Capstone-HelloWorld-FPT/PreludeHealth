import { useId } from "react"

import type { ComplaintCategory } from "@/features/home"

import { answererOf } from "./complaint-words"
import { Receivers } from "./receivers"

export function BeforeSending({
  category,
  isAboutHead,
  hasChosen,
  answerWorkingDays,
}: {
  category: ComplaintCategory | null
  isAboutHead: boolean
  hasChosen: boolean
  answerWorkingDays: number | null
}) {
  const id = useId()
  const answerer = category
    ? answererOf(category, isAboutHead)
    : "Người phụ trách"
  const within = answerWorkingDays
    ? ` trong tối đa ${answerWorkingDays} ngày làm việc`
    : ""

  return (
    <section
      aria-labelledby={id}
      className="space-y-2 rounded-lg bg-muted/50 p-3"
    >
      <h3 id={id} className="font-semibold">
        Sau khi bạn gửi
      </h3>
      <ol className="list-decimal space-y-1 pl-5">
        <li>Phòng khám xác nhận đã nhận ngay.</li>
        <li>
          {answerer} trả lời bạn{within}. Nếu chưa kịp, phòng khám phải báo bạn
          lý do và ngày trả lời mới.
        </li>
        <li>Bạn xem từng bước và đọc câu trả lời ở mục "Khiếu nại của bạn".</li>
      </ol>
      {isAboutHead && (
        <p>
          Nếu phòng khám chưa giao ai trả lời thay, phòng khám trả lời bạn bằng
          văn bản.
        </p>
      )}
      {category && hasChosen && (
        <Receivers category={category} isAboutHead={isAboutHead} />
      )}
      <p className="text-muted-foreground">
        Bạn vẫn được khám và tập như bình thường. Gửi ở đây không làm mất quyền
        khiếu nại tới cơ quan khác hoặc khởi kiện theo quy định của pháp luật.
      </p>
    </section>
  )
}
