import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  AnswerBox,
  DialogSection,
  Fact,
  ReaderList,
  StepBar,
  dataRequestAboutLabels,
  dataRequestKindLabels,
  formatMoment,
  formatShortDay,
  timeLeft,
} from "@/features/home"
import type { DataRequest } from "@/features/home"

import { outcomeLabels } from "./data-request-details"
import { DataRequestHistory } from "./data-request-history"
import { stepsOf } from "./data-request-steps"
import {
  channelNames,
  handlerRoleNames,
  readersOf,
  toldHow,
  whatHappensNow,
  whoseData,
} from "./data-request-words"
import { KeptParts } from "./kept-parts"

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
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            Yêu cầu về dữ liệu của bạn
          </DialogTitle>
          <DialogDescription>
            {dataRequestKindLabels[request.kind]} ·{" "}
            {dataRequestAboutLabels[request.about]}, gửi ngày{" "}
            {formatShortDay(request.received_on)}
          </DialogDescription>
        </DialogHeader>
        {isAnswered && details && <ClinicAnswer details={details} />}
        <StepBar
          label="Tiến trình yêu cầu"
          steps={stepsOf(request)}
          isOverdue={request.is_overdue}
        />
        <p className="font-medium">{whatHappensNow(request)}</p>
        {!isAnswered && <WhileOpen request={request} />}
        {details ? (
          <Matter request={request} details={details} />
        ) : (
          <p>
            Bạn không còn là người đại diện của người bệnh nên không xem được
            nội dung. Bạn vẫn thấy loại yêu cầu, hạn và trạng thái.
          </p>
        )}
      </DialogContent>
    </Dialog>
  )
}

function ClinicAnswer({ details }: { details: Details }) {
  const via = details.answered_via
  const role = details.handler_role
  const isDeskRole = role === "reception" || role === "admin"
  const answerer = isDeskRole
    ? `${handlerRoleNames[role]}: ${details.answered_by}`
    : details.answered_by

  return (
    <AnswerBox>
      {details.outcome && (
        <p className="font-medium">Kết quả: {outcomeLabels[details.outcome]}</p>
      )}
      <p className="whitespace-pre-wrap">{details.answer}</p>
      <p className="text-xs text-muted-foreground">
        {details.answered_by && `Người trả lời: ${answerer}. `}
        {details.answered_at && formatMoment(details.answered_at)}
        {via && `, ${toldHow[via]}`}
      </p>
    </AnswerBox>
  )
}

function deadlineText(day: string) {
  return `${formatShortDay(day)}, ${timeLeft(day)}`
}

function WhileOpen({ request }: { request: DataRequest }) {
  const { details, extended_due_on: newDue } = request
  const role = details?.handler_role ?? request.handler

  return (
    <dl className="space-y-3">
      <Fact label="Người xử lý">{handlerRoleNames[role]}</Fact>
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
        <Fact label="Vì sao phòng khám hẹn lại">
          {details.extension_reason}
        </Fact>
      )}
      {details?.handler_changed_at && (
        <Fact label="Yêu cầu đã được chuyển người xử lý">
          Người xử lý bây giờ là {handlerRoleNames[role]}.
          {details.handler_reason && ` Lý do: ${details.handler_reason}`}
        </Fact>
      )}
      {!request.is_overdue && (
        <Fact label="Nếu phòng khám chưa làm xong kịp">
          {newDue
            ? "Phòng khám đã gia hạn một lần và không được gia hạn thêm."
            : "Phòng khám chỉ được gia hạn một lần, trước khi hết hạn, và phải báo bạn lý do."}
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
  const { readers, note } = readersOf(request.about)
  const isAboutRecords =
    request.about === "clinical" &&
    (request.kind === "access" || request.kind === "provide")

  return (
    <>
      <DialogSection title="Yêu cầu bạn đã gửi">
        <dl className="space-y-3">
          <Fact label="Dữ liệu của ai">{whoseData(details)}</Fact>
          <Fact label="Cách gửi và lúc gửi">
            {channelNames[request.channel]}, {formatMoment(details.sent_at)}
          </Fact>
          <Fact label="Nội dung yêu cầu">{details.content}</Fact>
        </dl>
      </DialogSection>
      <KeptParts kept={details.kept} erased={details.erased} />
      <DialogSection title="Ai đọc được yêu cầu này">
        <ReaderList readers={readers} note={note} />
      </DialogSection>
      <DialogSection title="Các bước đã qua">
        <DataRequestHistory request={request} />
      </DialogSection>
      <DialogSection title="Quyền của bạn">
        <p>
          Chưa đồng ý với cách xử lý thì bạn gửi khiếu nại cho phòng khám ở mục
          "Khiếu nại của bạn".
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
