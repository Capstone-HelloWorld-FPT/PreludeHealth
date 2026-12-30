import { Fact, formatMoment } from "@/features/home"
import type { Complaint, ToldVia } from "@/features/home"

export const toldViaLabels: Record<ToldVia, string> = {
  app: "Trong ứng dụng",
  phone: "Điện thoại",
  paper: "Bằng giấy",
}

const told = (at: string | null, via: ToldVia | null) =>
  [at && formatMoment(at), via && toldViaLabels[via].toLowerCase()]
    .filter(Boolean)
    .join(", ")

export function ComplaintDetails({
  details,
}: {
  details: NonNullable<Complaint["details"]>
}) {
  return (
    <dl className="grid grid-cols-2 gap-3">
      <Fact label="Người gửi">
        {[details.sender_name, details.sender_phone].filter(Boolean).join(", ")}
      </Fact>
      {details.patient && (
        <Fact label="Người bệnh liên quan">{details.patient.full_name}</Fact>
      )}
      {details.is_about_head && (
        <Fact label="Liên quan tới Trưởng khoa">Có</Fact>
      )}
      <div className="col-span-2">
        <Fact label="Nội dung">{details.content}</Fact>
      </div>
      {details.acknowledged_at && (
        <Fact label="Đã báo người gửi">
          {told(details.acknowledged_at, details.acknowledged_via)}
        </Fact>
      )}
      {details.extension_reason && (
        <div className="col-span-2">
          <Fact label="Lý do gia hạn">{details.extension_reason}</Fact>
        </div>
      )}
      {details.reroute_reason && (
        <div className="col-span-2">
          <Fact label="Lý do chuyển loại">{details.reroute_reason}</Fact>
        </div>
      )}
      {details.answer && (
        <div className="col-span-2">
          <Fact label="Câu trả lời">{details.answer}</Fact>
        </div>
      )}
      {details.answered_at && (
        <Fact label="Đã trả lời">
          {told(details.answered_at, details.answered_via)}
        </Fact>
      )}
    </dl>
  )
}
