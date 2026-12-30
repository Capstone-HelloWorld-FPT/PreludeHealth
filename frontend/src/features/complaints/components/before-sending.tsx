import { useId } from "react"

import type { ComplaintCategory } from "@/features/home"

import { receiverOf } from "./complaint-words"

function answererFor(category: ComplaintCategory | null, isAboutHead: boolean) {
  if (isAboutHead) return "Người được giao trả lời thay"
  if (category === "clinical") return "Trưởng khoa"
  if (category === "administrative") return "Quản trị của phòng khám"
  return "Người phụ trách"
}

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
  const answerer = answererFor(category, isAboutHead)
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
        <p>
          <span className="font-medium">Người nhận khiếu nại: </span>
          {receiverOf(category, isAboutHead)}
        </p>
      )}
      <p className="text-muted-foreground">
        Bạn vẫn được khám và tập như bình thường. Gửi ở đây không làm mất quyền
        khiếu nại tới cơ quan khác hoặc khởi kiện theo quy định của pháp luật.
      </p>
    </section>
  )
}
