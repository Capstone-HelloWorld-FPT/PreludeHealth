import type { Complaint } from "./types"

export function complaintDue(complaint: Complaint) {
  if (complaint.status === "answered") return null
  const answerDue = complaint.extended_due_on ?? complaint.answer_due_on
  return complaint.status === "received" && complaint.ack_due_on < answerDue
    ? complaint.ack_due_on
    : answerDue
}
