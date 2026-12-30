import { Fact, formatMoment, toldViaLabels } from "@/features/home"
import type { Complaint, ToldVia } from "@/features/home"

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
      <Fact label="Người gửi khiếu nại">
        {[details.sender_name, details.sender_phone].filter(Boolean).join(", ")}
      </Fact>
      {details.patient && (
        <Fact label="Người bệnh liên quan">{details.patient.full_name}</Fact>
      )}
      {details.is_about_head && (
        <Fact label="Khiếu nại về chính Trưởng khoa">Có</Fact>
      )}
      <div className="col-span-2">
        <Fact label="Nội dung khiếu nại">{details.content}</Fact>
      </div>
      {details.acknowledged_at && (
        <Fact label="Đã báo cho người gửi là phòng khám đã nhận">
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
          <Fact label="Lý do đổi loại khiếu nại">{details.reroute_reason}</Fact>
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
