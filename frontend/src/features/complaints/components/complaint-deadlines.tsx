import { Fact, formatShortDay, timeLeft } from "@/features/home"
import type { Complaint } from "@/features/home"

import { staffAnswererNames } from "./complaint-words"

const deadlineText = (day: string) => `${formatShortDay(day)}, ${timeLeft(day)}`

export function ComplaintDeadlines({ complaint }: { complaint: Complaint }) {
  const { status, extended_due_on: newDue } = complaint
  const isOpen = status !== "answered"
  const due = newDue ?? complaint.answer_due_on

  return (
    <dl className="grid gap-3 sm:grid-cols-2">
      {isOpen && <Answerers complaint={complaint} />}
      {status === "received" && (
        <Fact label="Hạn báo cho người gửi là đã nhận">
          {deadlineText(complaint.ack_due_on)}
        </Fact>
      )}
      <Fact label={newDue ? "Hạn trả lời mới" : "Hạn trả lời"}>
        {isOpen ? deadlineText(due) : formatShortDay(due)}
      </Fact>
      {newDue && (
        <Fact label="Hạn trả lời lúc đầu">
          {formatShortDay(complaint.answer_due_on)}
        </Fact>
      )}
    </dl>
  )
}

function Answerers({ complaint }: { complaint: Complaint }) {
  const { details, needs_paper_answer: needsLetter } = complaint
  const handling = details?.handling
  if (!details || !handling || needsLetter) return null

  const namesOf = (isSystemAccount: boolean) =>
    handling.answerers
      .filter((one) => one.is_system_account === isSystemAccount)
      .map((one) => one.name)
      .join(", ")
  const staff = namesOf(false)
  const system = namesOf(true)
  const role = staffAnswererNames[details.answering_role]

  return (
    <div className="sm:col-span-2">
      <Fact label="Ai trả lời được lúc này">
        {staff
          ? `${role}: ${staff}`
          : `${role}: chưa có ai được giao quyền trả lời`}
        {system && `\nTài khoản quản trị cao nhất cũng trả lời được: ${system}`}
      </Fact>
    </div>
  )
}
