import { Fact, formatMoment, nameWithAge, toldWays } from "@/features/home"
import type { DataRequest, DataRequestOutcome, ToldVia } from "@/features/home"

import { KeptParts } from "./kept-parts"

export const outcomeLabels: Record<DataRequestOutcome, string> = {
  done: "Đã làm",
  partly_done: "Làm một phần",
  refused: "Từ chối",
}

const requesterLabels = {
  patient: "Người bệnh",
  representative: "Người đại diện",
  account_owner: "Chủ tài khoản",
}

const told = (at: string | null, via: ToldVia | null) =>
  [at && formatMoment(at), via && toldWays[via].toLowerCase()]
    .filter(Boolean)
    .join(", ")

export function DataRequestDetails({
  details,
}: {
  details: NonNullable<DataRequest["details"]>
}) {
  const { patient, account, outcome } = details
  const isPatient = details.requester_kind === "patient"
  const kind = requesterLabels[details.requester_kind].toLowerCase()
  const requester = `${details.requester_name} (${kind})`

  return (
    <>
      <dl className="grid grid-cols-2 gap-3">
        <Fact label="Người gửi yêu cầu">
          {patient && isPatient
            ? nameWithAge(requester, patient.date_of_birth)
            : requester}
        </Fact>
        {patient && !isPatient && (
          <Fact label="Người bệnh">
            {nameWithAge(patient.full_name, patient.date_of_birth)}
          </Fact>
        )}
        {account && (
          <Fact label="Tài khoản đăng nhập của">{account.full_name}</Fact>
        )}
        <div className="col-span-2">
          <Fact label="Nội dung yêu cầu">{details.content}</Fact>
        </div>
        {details.plan && (
          <div className="col-span-2">
            <Fact label="Phòng khám sẽ xử lý thế nào">{details.plan}</Fact>
          </div>
        )}
        {details.acknowledged_at && (
          <Fact label="Đã báo cách xử lý cho người yêu cầu">
            {told(details.acknowledged_at, details.acknowledged_via)}
          </Fact>
        )}
        {details.extension_reason && (
          <div className="col-span-2">
            <Fact label="Lý do hẹn ngày làm xong mới">
              {details.extension_reason}
            </Fact>
          </div>
        )}
        {details.handler_reason && (
          <div className="col-span-2">
            <Fact label="Lý do chuyển người xử lý">
              {details.handler_reason}
            </Fact>
          </div>
        )}
        {outcome && <Fact label="Kết quả">{outcomeLabels[outcome]}</Fact>}
        {details.answered_at && (
          <Fact label="Đã trả lời người yêu cầu">
            {told(details.answered_at, details.answered_via)}
          </Fact>
        )}
        {details.answer && (
          <div className="col-span-2">
            <Fact label="Câu trả lời">{details.answer}</Fact>
          </div>
        )}
      </dl>
      <KeptParts kept={details.kept} erased={details.erased} />
    </>
  )
}
