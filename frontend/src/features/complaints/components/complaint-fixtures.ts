import type { Complaint } from "@/features/home"

export const reduced: Complaint = {
  id: "c",
  channel: "phone",
  category: "clinical",
  received_on: "2026-01-05",
  ack_due_on: "2026-01-08",
  answer_due_on: "2026-01-14",
  extended_due_on: null,
  status: "received",
  is_overdue: false,
  needs_paper_answer: false,
  actions: [],
}

export const details: NonNullable<Complaint["details"]> = {
  is_about_head: false,
  sender_name: "Some Sender",
  sender_phone: "0900000000",
  can_tell_in_app: false,
  content: "The session was too short",
  acknowledged_at: null,
  acknowledged_via: null,
  acknowledged_by: null,
  extension_reason: null,
  extension_told_via: null,
  extended_at: null,
  answer: null,
  answered_at: null,
  answered_via: null,
  answered_by: null,
  rerouted_at: null,
  rerouted_by: null,
  reroute_reason: null,
  answering_role: "head",
  sent_at: "2026-01-05T02:00:00Z",
}

export const pageOf = (...complaints: Array<Complaint>) => ({
  body: {
    complaints,
    next_cursor: null,
    calendar: "none",
    answer_working_days: 7,
  },
})
