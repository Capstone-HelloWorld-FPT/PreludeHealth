import { useId } from "react"

import type { DataRequestAbout, DataRequestKind } from "@/features/home"

import type { Deadlines } from "../api/data-requests"
import { Receivers } from "./receivers"

export function BeforeSending({
  kind,
  about,
  deadlines,
  doctor,
}: {
  kind: DataRequestKind | null
  about: DataRequestAbout | null
  deadlines: Deadlines
  doctor?: string | null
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
            Được dời hạn một lần, thêm tối đa {allowance.extension_days} ngày,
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
      {about && (
        <Receivers
          about={about}
          handler={doctor ? "main_doctor" : undefined}
          doctor={doctor}
        />
      )}
    </section>
  )
}
