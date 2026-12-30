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
  complaintCategoryLabels,
  formatMoment,
  formatShortDay,
  timeLeft,
} from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintHistory } from "./complaint-history"
import { ComplaintProgress } from "./complaint-progress"
import {
  answererNames,
  categoryDescriptions,
  channelNames,
  readersOf,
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
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Khiếu nại của bạn</DialogTitle>
          <DialogDescription>
            Khiếu nại {category}, gửi ngày{" "}
            {formatShortDay(complaint.received_on)}
          </DialogDescription>
        </DialogHeader>
        {complaint.details && (
          <OpenedComplaint complaint={complaint} details={complaint.details} />
        )}
      </DialogContent>
    </Dialog>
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
  const { readers, note } = readersOf(complaint.category, details.is_about_head)

  return (
    <>
      {isAnswered && <ClinicAnswer details={details} />}
      <ComplaintProgress complaint={complaint} />
      <p className="font-medium">{whatHappensNow(complaint)}</p>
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
      <DialogSection title="Ai đọc được khiếu nại này">
        <ReaderList readers={readers} note={note} />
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
  const answerer = [answererNames[details.answering_role], details.answered_by]
    .filter(Boolean)
    .join(": ")

  return (
    <AnswerBox>
      <p className="whitespace-pre-wrap">
        {written ??
          "Phòng khám trả lời bạn bằng văn bản. Nội dung không được chép vào ứng dụng."}
      </p>
      <p className="text-xs text-muted-foreground">
        {written && `Người trả lời: ${answerer}. `}
        {!written &&
          details.answered_by &&
          `Người ghi lại việc gửi: ${details.answered_by}. `}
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
      <Fact label="Người trả lời bạn">
        {answererNames[details.answering_role]}
      </Fact>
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
      {details.rerouted_at && (
        <Fact label="Khiếu nại đã được chuyển">
          Người trả lời bạn bây giờ là {answererNames[details.answering_role]}.
          {details.reroute_reason && ` Lý do: ${details.reroute_reason}`}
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
