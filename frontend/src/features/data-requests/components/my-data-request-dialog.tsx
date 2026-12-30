import {
  AnswerBox,
  DialogSection,
  Fact,
  ScrollingDialog,
  StepBar,
  dataRequestAboutLabels,
  dataRequestKindLabels,
  formatBirthDate,
  formatMoment,
  formatShortDay,
  timeLeft,
  titled,
  toldWays,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { outcomeLabels } from "./data-request-details"
import { DataRequestHistory } from "./data-request-history"
import { stepsOf } from "./data-request-steps"
import {
  asMainDoctor,
  channelNames,
  mainDoctorOf,
  whatHappensNow,
  whoseData,
} from "./data-request-words"
import { KeptParts } from "./kept-parts"
import { Receivers } from "./receivers"

type Details = NonNullable<DataRequest["details"]>

export function MyDataRequestDialog({
  request,
  onClose,
}: {
  request: DataRequest
  onClose: () => void
}) {
  const isAnswered = request.status === "answered"
  const { details } = request

  return (
    <ScrollingDialog
      title="Yêu cầu về dữ liệu của bạn"
      description={`${dataRequestKindLabels[request.kind]} · ${dataRequestAboutLabels[request.about]}, gửi ngày ${formatShortDay(request.received_on)}`}
      onClose={onClose}
    >
      {isAnswered && details && <ClinicAnswer details={details} />}
      <StepBar
        label="Tiến trình yêu cầu"
        steps={stepsOf(request)}
        isOverdue={request.is_overdue}
      />
      <p className="font-medium">{whatHappensNow(request)}</p>
      <Receivers
        about={request.about}
        handler={details?.handler_role ?? request.handler}
        doctor={mainDoctorOf(request)}
        answeredBy={details && answeredBy(details)}
      />
      {!isAnswered && <WhileOpen request={request} />}
      {details ? (
        <Matter request={request} details={details} />
      ) : (
        <p>
          Bạn không còn là người đại diện của người bệnh nên không xem được nội
          dung. Bạn vẫn thấy loại yêu cầu, hạn và trạng thái.
        </p>
      )}
    </ScrollingDialog>
  )
}

function answeredBy({ answered_by, answered_by_title, main_doctor }: Details) {
  if (!answered_by) return null
  if (answered_by === main_doctor) return asMainDoctor(answered_by)
  return titled(answered_by, answered_by_title)
}

function ClinicAnswer({ details }: { details: Details }) {
  const way = details.answered_via && toldWays[details.answered_via]
  const at = details.answered_at && formatMoment(details.answered_at)

  return (
    <AnswerBox>
      {details.outcome && (
        <p className="font-medium">Kết quả: {outcomeLabels[details.outcome]}</p>
      )}
      <p className="whitespace-pre-wrap">{details.answer}</p>
      <p className="text-xs text-muted-foreground">
        Trả lời lúc {at}
        {way && `, ${way.toLowerCase()}`}.
      </p>
    </AnswerBox>
  )
}

function deadlineText(day: string) {
  return `${formatShortDay(day)}, ${timeLeft(day)}`
}

function WhileOpen({ request }: { request: DataRequest }) {
  const { details, extended_due_on: newDue } = request

  return (
    <dl className="space-y-3">
      {request.status === "received" && (
        <Fact label="Hạn phòng khám báo cách xử lý">
          {deadlineText(request.ack_due_on)}
        </Fact>
      )}
      <Fact label={newDue ? "Hạn làm xong mới" : "Hạn làm xong"}>
        {deadlineText(newDue ?? request.due_on)}
      </Fact>
      {newDue && (
        <Fact label="Hạn làm xong lúc đầu">
          {formatShortDay(request.due_on)}
        </Fact>
      )}
      {request.needs_outside_party && (
        <Fact label="Vì sao hạn dài hơn thường lệ">
          Cần đơn vị khác cùng xử lý nên luật cho thêm ngày.
        </Fact>
      )}
      {details?.plan && (
        <Fact label="Phòng khám sẽ xử lý thế nào">{details.plan}</Fact>
      )}
      {details?.extension_reason && (
        <Fact label="Vì sao phòng khám dời hạn">
          {details.extension_reason}
        </Fact>
      )}
      {details?.handler_reason && (
        <Fact label="Vì sao yêu cầu được chuyển người xử lý">
          {details.handler_reason}
        </Fact>
      )}
      {!request.is_overdue && (
        <Fact label="Nếu phòng khám chưa làm xong kịp">
          {newDue
            ? "Phòng khám đã dời hạn một lần và không được dời thêm."
            : "Phòng khám chỉ được dời hạn một lần, trước khi hết hạn, và phải báo bạn lý do."}
        </Fact>
      )}
    </dl>
  )
}

function Matter({
  request,
  details,
}: {
  request: DataRequest
  details: Details
}) {
  const isAboutRecords =
    request.about === "clinical" &&
    (request.kind === "access" || request.kind === "provide")

  return (
    <>
      <DialogSection title="Yêu cầu bạn đã gửi">
        <dl className="space-y-3">
          <Fact label="Dữ liệu của ai">{whoseData(details)}</Fact>
          <Fact label="Gửi yêu cầu qua">
            {channelNames[request.channel]},{" "}
            {request.channel === "app"
              ? `lúc ${formatMoment(details.sent_at)}`
              : `ngày ${formatBirthDate(request.received_on)}`}
          </Fact>
          <Fact label="Nội dung yêu cầu">{details.content}</Fact>
        </dl>
      </DialogSection>
      <KeptParts kept={details.kept} erased={details.erased} />
      <DialogSection title="Các bước đã qua">
        <DataRequestHistory request={request} />
      </DialogSection>
      <DialogSection title="Quyền của bạn">
        <p>
          Nếu bạn không đồng ý với cách xử lý, bạn gửi khiếu nại cho phòng khám
          ở mục "Khiếu nại của bạn".
        </p>
        <p>
          Bạn vẫn có quyền khiếu nại tới cơ quan khác hoặc khởi kiện theo quy
          định của pháp luật.
        </p>
        {isAboutRecords && (
          <p>
            Muốn đọc, sao chụp bệnh án gốc hoặc nhận bản tóm tắt bệnh án, bạn
            làm đơn bằng văn bản tại phòng khám.
          </p>
        )}
      </DialogSection>
    </>
  )
}
