import {
  AnswerBox,
  DialogSection,
  Fact,
  ScrollingDialog,
  complaintCategoryLabels,
  formatBirthDate,
  formatMoment,
  formatShortDay,
  timeLeft,
  titled,
  toldWays,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintHistory } from "./complaint-history"
import { ComplaintProgress } from "./complaint-progress"
import {
  categoryDescriptions,
  channelNames,
  whatHappensNow,
  wishText,
} from "./complaint-words"
import { Receivers } from "./receivers"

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
  const isLetterInstead =
    details.answering_role === "nobody" &&
    Boolean(details.wanted_via) &&
    details.wanted_via !== "paper"

  return (
    <>
      {isAnswered && <ClinicAnswer details={details} />}
      <ComplaintProgress complaint={complaint} />
      <p className="font-medium">{whatHappensNow(complaint)}</p>
      <Receivers
        category={complaint.category}
        isAboutHead={details.is_about_head}
        role={details.answering_role}
        answeredBy={
          details.answer &&
          details.answered_by &&
          titled(details.answered_by, details.answered_by_title)
        }
      />
      {!isAnswered && <WhileOpen complaint={complaint} details={details} />}
      <DialogSection title="Khiếu nại bạn đã gửi">
        <dl className="space-y-3">
          <Fact label="Loại khiếu nại">
            {categoryDescriptions[complaint.category]}
            {details.is_about_head && ". Khiếu nại này về chính Trưởng khoa"}
          </Fact>
          <Fact label="Gửi khiếu nại qua">
            {channelNames[complaint.channel]},{" "}
            {complaint.channel === "app"
              ? `lúc ${formatMoment(details.sent_at)}`
              : `ngày ${formatBirthDate(complaint.received_on)}`}
          </Fact>
          {details.wanted_via && (
            <Fact label="Nhận câu trả lời qua">
              {wishText(details.wanted_via, details.wanted_contact)}
              {isLetterInstead &&
                ". Khiếu nại này được trả lời bằng văn bản, khác với cách bạn chọn."}
            </Fact>
          )}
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
  const way = details.answered_via && toldWays[details.answered_via]
  const at = details.answered_at && formatMoment(details.answered_at)
  const recorder =
    details.answered_by &&
    titled(details.answered_by, details.answered_by_title)

  return (
    <AnswerBox>
      <p className="whitespace-pre-wrap">
        {written ??
          "Phòng khám trả lời bạn bằng văn bản. Nội dung thư không lưu trong ứng dụng."}
      </p>
      <p className="text-xs text-muted-foreground">
        {written && `Trả lời lúc ${at}, ${way?.toLowerCase()}.`}
        {!written && recorder && `${recorder} ghi lại việc gửi thư lúc ${at}.`}
        {!written && !recorder && `Thư được ghi là đã gửi lúc ${at}.`}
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
        <Fact label="Vì sao phòng khám dời hạn">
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
          Phòng khám phải báo bạn lý do và hạn trả lời mới.
        </Fact>
      )}
    </dl>
  )
}
