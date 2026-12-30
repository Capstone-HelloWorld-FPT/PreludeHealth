import type { DataRequest } from "./types"

export function dataRequestDue(request: DataRequest) {
  if (request.status === "answered") return null
  const answerDue = request.extended_due_on ?? request.due_on
  return request.status === "received" && request.ack_due_on < answerDue
    ? request.ack_due_on
    : answerDue
}
