import {
  AnswerBox,
  DialogSection,
  Fact,
  ScrollingDialog,
  complaintCategoryLabels,
  formatMoment,
  formatShortDay,
  timeLeft,
  titled,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintHistory } from "./complaint-history"
import { ComplaintProgress } from "./complaint-progress"
import {
  answererNames,
  categoryDescriptions,
  channelNames,
  receiverOf,
  toldHow,
  whatHappensNow,
} from "./complaint-words"

type Details = NonNullable<Complaint["details"]>

export function MyComplaintDialog({
  complaint,
  onClose,
}: {
  complaint: Complaint
  onClose: () => void
}) {
  const category = complaintCategoryLabels[complaint.category].toLowerCase()

  return (
    <ScrollingDialog
      title="Khiếu nại của bạn"
      description={`Khiếu nại ${category}, gửi ngày ${formatShortDay(complaint.received_on)}`}
      onClose={onClose}
    >
      {complaint.details && (
        <OpenedComplaint complaint={complaint} details={complaint.details} />
      )}
    </ScrollingDialog>
  )
}

function OpenedComplaint({
  complaint,
  details,
}: {
  complaint: Complaint
  details: Details
}) {
  const isAnswered = complaint.status === "answered"

  return (
    <>
      {isAnswered && <ClinicAnswer details={details} />}
      <ComplaintProgress complaint={complaint} />
      <p className="font-medium">{whatHappensNow(complaint)}</p>
      <dl>
        <Fact label="Người nhận khiếu nại">
          {receiverOf(
            complaint.category,
            details.is_about_head,
            details.answering_role
          )}
        </Fact>
      </dl>
      {!isAnswered && <WhileOpen complaint={complaint} details={details} />}
      <DialogSection title="Khiếu nại bạn đã gửi">
        <dl className="space-y-3">
          <Fact label="Loại khiếu nại">
            {categoryDescriptions[complaint.category]}
            {details.is_about_head && ". Về chính Trưởng khoa"}
          </Fact>
          <Fact label="Cách gửi và lúc gửi">
            {channelNames[complaint.channel]}, {formatMoment(details.sent_at)}
          </Fact>
          <Fact label="Nội dung khiếu nại">{details.content}</Fact>
        </dl>
      </DialogSection>
      <DialogSection title="Các bước đã qua">
        <ComplaintHistory complaint={complaint} showsReasons={isAnswered} />
      </DialogSection>
      <DialogSection title="Quyền của bạn">
        <p>
          Bạn vẫn được khám và tập như bình thường trong lúc khiếu nại được xử
          lý.
        </p>
        <p>
          Bạn vẫn có quyền khiếu nại tới cơ quan khác hoặc khởi kiện theo quy
          định của pháp luật.
        </p>
      </DialogSection>
    </>
  )
}

function ClinicAnswer({ details }: { details: Details }) {
  const written = details.answer
  const via = details.answered_via
  const answeredBy =
    details.answered_by &&
    titled(details.answered_by, details.answered_by_title)
  const answerer = answeredBy || answererNames[details.answering_role]

  return (
    <AnswerBox>
      <p className="whitespace-pre-wrap">
        {written ??
          "Phòng khám trả lời bạn bằng văn bản. Nội dung không được chép vào ứng dụng."}
      </p>
      <p className="text-xs text-muted-foreground">
        {written && `Người trả lời: ${answerer}. `}
        {!written && answeredBy && `Người ghi lại việc gửi: ${answeredBy}. `}
        {details.answered_at && formatMoment(details.answered_at)}
        {via && `, ${toldHow[via]}`}
      </p>
    </AnswerBox>
  )
}

function WhileOpen({
  complaint,
  details,
}: {
  complaint: Complaint
  details: Details
}) {
  const newDue = complaint.extended_due_on
  const due = newDue ?? complaint.answer_due_on

  return (
    <dl className="space-y-3">
      <Fact label={newDue ? "Hạn trả lời mới" : "Hạn trả lời"}>
        {formatShortDay(due)}, {timeLeft(due)}
      </Fact>
      {newDue && (
        <Fact label="Hạn trả lời lúc đầu">
          {formatShortDay(complaint.answer_due_on)}
        </Fact>
      )}
      {details.extension_reason && (
        <Fact label="Vì sao phòng khám hẹn lại">
          {details.extension_reason}
        </Fact>
      )}
      {details.reroute_reason && (
        <Fact label="Vì sao khiếu nại được chuyển">
          {details.reroute_reason}
        </Fact>
      )}
      {!complaint.is_overdue && (
        <Fact label="Nếu phòng khám trả lời trễ">
          Phòng khám phải báo bạn lý do và ngày trả lời mới. Hệ thống tự nhắc
          người trả lời và Quản trị khi đến hạn.
        </Fact>
      )}
    </dl>
  )
}
