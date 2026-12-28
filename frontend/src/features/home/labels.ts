import type {
  CallTask,
  ClinicalStage,
  DayEntry,
  DayStatus,
  ExerciseResult,
  Symptom,
  TherapyOrder,
} from "./types"

export const statusLabels: Record<DayStatus, string> = {
  booked: "Booked",
  checked_in: "Arrived",
  completed: "Completed",
  not_done: "Not done",
  missed: "Missed",
  cancelled: "Cancelled",
}

export const kindLabels: Record<DayEntry["kind"], string> = {
  first: "First visit",
  follow_up: "Follow-up",
  review: "Review",
  therapy_session: "Therapy session",
  assessment: "Assessment",
}

export const stageLabels: Record<ClinicalStage, string> = {
  flaccid: "Flaccid",
  spastic: "Spastic",
  integration: "Integration",
}

export const skillLabels: Record<TherapyOrder["skill"], string> = {
  physical: "Physical therapy",
  occupational: "Occupational therapy",
  speech: "Speech therapy",
}

export const callLabels: Record<CallTask["kind"], string> = {
  choose_day: "Another doctor covers their visit. Ask if they keep the day.",
  rebook: "Find them a new time.",
  book_planned: "Their planned week has a shift now. Book the visit.",
  slot_free: "A slot they are waiting for is free.",
  tell_change: "Tell them about a change to their booking.",
  ask_why_cancelled: "They keep cancelling. Ask why.",
}

export const symptomLabels: Record<Symptom, string> = {
  face_droop: "Face droops on one side",
  weakness: "New weakness or numbness",
  speech: "Trouble speaking",
  chest_or_breath: "Chest pain or hard to breathe",
  faint_or_seizure: "Fainted or had a seizure",
  fall: "Fell",
  pain: "More pain",
  other: "Something else",
}

/** Each may be a stroke or a heart attack. The API decides the same way. */
export const urgentSymptoms: Array<Symptom> = [
  "face_droop",
  "weakness",
  "speech",
  "chest_or_breath",
  "faint_or_seizure",
]

export const resultLabels: Record<ExerciseResult, string> = {
  done: "Done",
  partial: "Partly",
  not_done: "Not done",
}
