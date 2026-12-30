import { useId } from "react"

import type { ComplaintCategory } from "@/features/home"

import { readersOf } from "./complaint-words"

function answererFor(category: ComplaintCategory | null, isAboutHead: boolean) {
  if (isAboutHead) return "Người duyệt thứ hai (không phải Trưởng khoa)"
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
          Nếu phòng khám không có người duyệt thứ hai, phòng khám trả lời bạn
          bằng văn bản.
        </p>
      )}
      {category && hasChosen && (
        <Readers category={category} isAboutHead={isAboutHead} />
      )}
      <p className="text-muted-foreground">
        Bạn vẫn được khám và tập như bình thường. Gửi ở đây không làm mất quyền
        khiếu nại tới cơ quan khác hoặc khởi kiện theo quy định của pháp luật.
      </p>
    </section>
  )
}

function Readers({
  category,
  isAboutHead,
}: {
  category: ComplaintCategory
  isAboutHead: boolean
}) {
  const { readers, note } = readersOf(category, isAboutHead)

  return (
    <div>
      <p className="font-medium">Ai đọc được nội dung</p>
      <ul className="list-disc pl-5">
        {readers.map((reader) => (
          <li key={reader}>{reader}</li>
        ))}
      </ul>
      {note && <p className="text-muted-foreground">{note}</p>}
    </div>
  )
}
