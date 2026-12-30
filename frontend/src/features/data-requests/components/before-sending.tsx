import { useId } from "react"

import { ReaderList } from "@/features/home"
import type { DataRequestAbout, DataRequestKind } from "@/features/home"

import type { Deadlines } from "../api/data-requests"
import { readersOf } from "./data-request-words"

const handlerSentences: Record<DataRequestAbout, string> = {
  administrative: "Lễ tân xử lý.",
  clinical: "Bác sĩ chính của người bệnh xử lý, chưa có thì Trưởng khoa.",
  account: "Quản trị của phòng khám xử lý.",
  files: "Quản trị của phòng khám xử lý.",
}

export function BeforeSending({
  kind,
  about,
  deadlines,
}: {
  kind: DataRequestKind | null
  about: DataRequestAbout | null
  deadlines: Deadlines
}) {
  const id = useId()
  const allowance = deadlines.allowances.find((it) => it.kind === kind)

  return (
    <section
      aria-labelledby={id}
      className="space-y-2 rounded-lg bg-muted/50 p-3"
    >
      <h3 id={id} className="font-semibold">
        Sau khi bạn gửi
      </h3>
      <ol className="list-decimal space-y-1 pl-5">
        <li>
          Phòng khám báo cho bạn sẽ làm thế nào trong{" "}
          {deadlines.acknowledge_working_days} ngày làm việc.
        </li>
        {allowance ? (
          <li>
            Phòng khám làm xong trong {allowance.answer_days} ngày, cần đơn vị
            khác cùng xử lý thì {allowance.answer_days_with_outside_party} ngày.
            Được gia hạn một lần, thêm tối đa {allowance.extension_days} ngày,
            và phải báo bạn lý do.
          </li>
        ) : (
          <li>Hạn làm xong tùy loại yêu cầu bạn chọn.</li>
        )}
        <li>Bạn xem từng bước và đọc câu trả lời ngay trong ứng dụng.</li>
      </ol>
      {kind === "erase" && (
        <p>
          Bệnh án, bằng chứng đồng ý và nhật ký còn hạn lưu thì chưa xóa được.
          Phòng khám báo rõ phần nào còn giữ và vì sao.
        </p>
      )}
      {about && <Readers about={about} />}
    </section>
  )
}

function Readers({ about }: { about: DataRequestAbout }) {
  const { readers, note } = readersOf(about)

  return (
    <div>
      <p>{handlerSentences[about]}</p>
      <p className="font-medium">Ai đọc được nội dung</p>
      <ReaderList readers={readers} note={note} />
    </div>
  )
}
