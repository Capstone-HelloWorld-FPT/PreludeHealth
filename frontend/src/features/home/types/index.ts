export type Person = { id: number; full_name: string }

export type Patient = {
  id: string
  full_name: string
  /** YYYY-MM-DD */
  date_of_birth: string | null
}

export type Access = {
  /** The permissions the account holds, such as `appointments.manage`. */
  nodes: Array<string>
  /** The API logs every list of patients' records that a super admin opens. */
  isSuperAdmin: boolean
}

type VisitStatus =
  "planned" | "booked" | "checked_in" | "completed" | "missed" | "cancelled"

export type Visit = {
  id: string
  patient: Patient
  doctor: Person
  covering_doctor: Person | null
  kind: "first" | "follow_up" | "review"
  status: VisitStatus
  /** Null while only the week is planned. */
  starts_at: string | null
  ends_at: string | null
  /** Whether the patient keeps the day when another doctor covers. */
  patient_choice: "waiting" | "keep_day" | "reschedule" | null
}

export type TherapySession = {
  id: string
  patient: Patient
  therapist: Person
  covering_therapist: Person | null
  status:
    "booked" | "checked_in" | "recorded" | "not_done" | "missed" | "cancelled"
  is_assessment_only: boolean
  starts_at: string
  ends_at: string
}

export type DayStatus = Exclude<VisitStatus, "planned"> | "not_done"

/** A visit or a therapy session with a time. */
export type DayEntry = {
  id: string
  kind: Visit["kind"] | "therapy_session" | "assessment"
  patient: Patient
  /** Whom the patient meets. */
  staff: Person
  isCovering: boolean
  status: DayStatus
  starts_at: string
  ends_at: string | null
  /** The patient hasn't said whether they keep the day with a covering doctor. */
  isUnanswered: boolean
}

export type Notification = {
  id: string
  title: string
  body: string
  read_at: string | null
  created_at: string
}

export type CallTask = {
  id: string
  patient: Patient
  kind:
    | "choose_day"
    | "rebook"
    | "book_planned"
    | "slot_free"
    | "tell_change"
    | "ask_why_cancelled"
    | "stop_exercising"
    | "sign_again"
    | "find_representative"
  visit_id: string | null
  created_at: string
}

export type TherapyOrder = {
  id: string
  patient: Patient
  kind: "therapy" | "assessment"
  skill: "physical" | "occupational" | "speech"
  session_count: number | null
  preferred_therapist: Person | null
  created_at: string
}

export type TherapyOrders = {
  assigned_by: "receptionist" | "main_doctor"
  orders: Array<TherapyOrder>
}

export type TherapistCandidate = {
  therapist: Person
  is_working_now: boolean
  /** Empty for somebody who can only assess the patient right now. */
  next_slots: Array<{ shift_id: string; starts_at: string }>
}

export type ClinicalStage = "flaccid" | "spastic" | "integration"

export type StrokeType = "ischemic" | "hemorrhagic" | "unknown"

export type AffectedSide = "left" | "right" | "bilateral"

export type Limb = "left_arm" | "right_arm" | "left_leg" | "right_leg"

export type Proposal = {
  id: string
  patient: Patient
  kind: "clinical_stage" | "roadmap_change"
  target_stage: ClinicalStage | null
  changes: Array<{
    action: "add" | "remove" | "reduce_dose" | "change"
    technique_id: string
    body_region: Limb | ""
    name: string
    note?: string
  }>
  is_for_earlier_version: boolean
  reason: string
  sent_by: Person
  created_at: string
}

export type DoctorChange = {
  id: string
  patient: Patient
  from: Person
  to: Person
  reason: string
  requested_by: Person
  created_at: string
  has_handover: boolean
}

export type DoctorChangeDetail = {
  request: DoctorChange
  handover_note: string | null
  /** The old main doctor left, so whoever decides writes the handover. */
  has_from_left: boolean
}

export type WaitingDraft = {
  id: string
  patient: Patient
  version_no: number
  name?: string
  created_at: string
}

export type WaitingStage = {
  examination_id: string
  patient: Patient
  clinical_stage: ClinicalStage
  reason: string | null
  proposed_by: Person
  proposed_at: string
}

export type TimeStage =
  "hyperacute" | "early_recovery" | "late_recovery" | "chronic"

export type WaitingTimeStage = Omit<WaitingStage, "clinical_stage"> & {
  time_stage: TimeStage
}

export type WaitingDecisions = {
  roadmap_drafts: Array<WaitingDraft>
  clinical_stages: Array<WaitingStage>
  time_stages: Array<WaitingTimeStage>
}

export type WaitingClinicConsent = {
  roadmap_version_id: string
  version_no: number
  name?: string
  approved_at: string
  patient: Patient
}

export type DroppedSuggestion = {
  name: string
  reason: "not_offered" | "repeated" | "no_citation" | "too_many"
}

export type RoadmapVersionDetail = {
  version: {
    name?: string
    dropped_suggestions?: Array<DroppedSuggestion>
    items: Array<{
      id: string
      name: string
      origin: "ai" | "doctor"
      ai_reason?: string
      dose: string | null
      frequency: string | null
      stop_signs: string | null
      safety_note: string | null
      group: "suitable" | "caution" | null
      is_home: boolean
      home_times_per_day: number | null
      home_support: string | null
      home_stop_when: string | null
      citations: Array<{
        passage_id: number
        document_title: string
        document_number: string
        heading: string
        quote: string
        page: number | null
        is_in_force: boolean
      }>
    }>
  }
  /** Names of exercises. */
  changes_from_current: {
    added: Array<string>
    removed: Array<string>
    changed: Array<string>
  }
}

export type DataBreach = {
  id: string
  detected_at: string
  is_attack: boolean
  data_kinds: string
  affected_count: number | null
  consequences: string | null
  actions_taken: string | null
  reported_by: Person
  authority_due_at: string
  attack_due_at: string | null
  attack_reported_at: string | null
  authority_notified_at: string | null
  patients_notified_at: string | null
  resolved_at: string | null
  breach_level: string | null
}

export type Symptom =
  | "face_droop"
  | "weakness"
  | "speech"
  | "chest_or_breath"
  | "faint_or_seizure"
  | "choking"
  | "fracture"
  | "confusion"
  | "fall"
  | "pain"
  | "dizziness"
  | "fatigue"
  | "other"

/** Somebody feels unwell. Until it is closed they may not exercise. */
export type UnwellAlert = {
  id: string
  episode_id: string
  patient: Patient
  phone: string | null
  /** A note is only recorded, and stops no exercise. */
  level: "urgent" | "attention" | "note"
  symptoms: Array<Symptom>
  note: string | null
  reported_by: Person
  reported_at: string
  source: "app" | "chatbot"
  /** Only the main doctor closes it. */
  may_close: boolean
}

/** Who the clinic is and how to reach it. */
export type ClinicProfile = {
  name: string
  license_no: string
  scope: string
  phone: string
  duty_phone: string
  nearby_hospitals: Array<{ name: string; phone: string; address?: string }>
}

export type ExerciseResult = "done" | "partial" | "not_done"

export type HomeExercise = {
  id: string
  name: string
  dose: string | null
  frequency: string | null
  stop_signs: string | null
  safety_note: string | null
  support: string | null
  stop_when: string | null
  is_today: boolean
  times_per_day: number
  done_today: number
}

export type MyExercises = {
  /** Null while they aren't in treatment. */
  episode_id: string | null
  state: "none" | "not_agreed" | "paused" | "alert" | "active" | "no_address"
  exercises: Array<HomeExercise>
}

type TaskOf<TKind extends string, TItem> = {
  kind: TKind
  id: string
  /** When it began to wait. */
  since: string
  item: TItem
}

export type CloseReason =
  | "completed"
  | "patient_stopped"
  | "lost_contact"
  | "doctor_stopped"
  | "condition_changed"
  | "out_of_scope"
  | "transferred"
  | "deceased"

/** An attempt to end a treatment. Whoever ends it early needs a second side. */
export type Closure = {
  id: string
  episode_id: string
  patient: Patient
  reason: CloseReason
  status: "pending" | "approved" | "closed" | "withdrawn" | "rejected"
  summary: string
  is_commitment_signed: boolean
  /** The first day it may end, as YYYY-MM-DD. */
  due_on: string | null
  /** Whether somebody can act on it now. */
  is_due: boolean
  requested_by: Person
  requested_at: string
  decided_by: Person | null
  decision_note: string | null
  closed_at: string | null
}

/** An assessment this account has to do itself. */
export type AssignedOrder = TherapyOrder & { therapist: Person | null }

/** Something that waits for this account. */
export type Task =
  | TaskOf<"alert", UnwellAlert>
  | TaskOf<"call", CallTask>
  | TaskOf<"order", TherapyOrder>
  | TaskOf<"assessment", AssignedOrder>
  | TaskOf<"proposal", Proposal>
  | TaskOf<"handover", DoctorChange>
  | TaskOf<"doctor_change", DoctorChange>
  | TaskOf<"draft", WaitingDraft>
  | TaskOf<
      "clinic_consent",
      Pick<
        WaitingClinicConsent,
        "roadmap_version_id" | "version_no" | "name" | "patient"
      >
    >
  | TaskOf<"stage", WaitingStage>
  | TaskOf<"time_stage", WaitingTimeStage>
  | TaskOf<"breach", DataBreach>
  | TaskOf<"closure", Closure>
  | TaskOf<"complaint", Complaint>
  | TaskOf<"data_request", DataRequest>

/** A task with a form of its own, instead of a page. */
export type DialogTask = Exclude<
  Task,
  { kind: "assessment" | "complaint" | "data_request" }
>

export type DataRequestKind =
  "access" | "correct" | "provide" | "restrict" | "object" | "erase"

export type DataRequestAbout =
  "administrative" | "clinical" | "account" | "files"

export type DataRequestHandler = "reception" | "main_doctor" | "admin"

export type DataRequestHandlerRole = DataRequestHandler | "head"

export type DataRequestAction = "acknowledge" | "reassign" | "extend" | "answer"

export type DataRequestOutcome = "done" | "partly_done" | "refused"

export type DataRequest = {
  id: string
  channel: "app" | "counter"
  subject: "patient" | "account"
  kind: DataRequestKind
  about: DataRequestAbout
  received_on: string
  ack_due_on: string
  due_on: string
  needs_outside_party: boolean
  extended_due_on: string | null
  status: "received" | "in_progress" | "answered"
  handler: DataRequestHandler
  is_overdue: boolean
  actions: Array<DataRequestAction>
  extendable_until: string | null
  details?: {
    requester_kind: "patient" | "representative" | "account_owner"
    requester_name: string
    can_tell_in_app: boolean
    patient?: { id: string; full_name: string; date_of_birth: string | null }
    account?: { id: number; full_name: string }
    content: string
    plan: string | null
    acknowledged_at: string | null
    acknowledged_via: ToldVia | null
    acknowledged_by: string | null
    acknowledged_by_title?: Title | null
    extension_reason: string | null
    extension_told_via: ToldVia | null
    extended_at: string | null
    outcome: DataRequestOutcome | null
    answer: string | null
    answered_at: string | null
    answered_via: ToldVia | null
    answered_by: string | null
    answered_by_title?: Title | null
    handler_changed_at: string | null
    handler_changed_by: string | null
    handler_changed_by_title?: Title | null
    handler_reason: string | null
    handler_role: DataRequestHandlerRole
    main_doctor?: string | null
    sent_at: string
    kept: Array<{ code: string; name: string; reason: string; basis: string }>
    erased: Array<"avatar">
    erasable: Array<"avatar">
  }
}

export type ComplaintCategory = "clinical" | "administrative"

export type ToldVia = "app" | "phone" | "paper"

export type ComplaintAction = "acknowledge" | "answer" | "reroute" | "extend"

export type AnsweringRole = "head" | "second_approver" | "admin" | "nobody"

export type Title =
  "head" | "second_approver" | "doctor" | "therapist" | "reception" | "admin"

export type Complaint = {
  id: string
  channel: "app" | "counter" | "phone"
  category: ComplaintCategory
  received_on: string
  ack_due_on: string
  answer_due_on: string
  extended_due_on: string | null
  status: "received" | "acknowledged" | "answered"
  is_overdue: boolean
  needs_paper_answer: boolean
  actions: Array<ComplaintAction>
  details?: {
    is_about_head: boolean
    sender_name: string
    sender_phone: string | null
    can_tell_in_app: boolean
    patient?: Patient
    content: string
    acknowledged_at: string | null
    acknowledged_via: ToldVia | null
    acknowledged_by: string | null
    acknowledged_by_title?: Title | null
    extension_reason: string | null
    extension_told_via: ToldVia | null
    extended_at: string | null
    answer: string | null
    answered_at: string | null
    answered_via: ToldVia | null
    answered_by: string | null
    answered_by_title?: Title | null
    rerouted_at: string | null
    rerouted_by: string | null
    rerouted_by_title?: Title | null
    reroute_reason: string | null
    answering_role: AnsweringRole
    wanted_via?: ToldVia | null
    wanted_contact?: string | null
    other_via_reason?: string | null
    sent_at: string
    handling?: {
      answerers: Array<{
        name: string
        title?: Title | null
        is_system_account: boolean
      }>
      main_doctor: string | null
      is_patient_sender: boolean
      can_open_record: boolean
      recorded_by: string | null
      recorded_by_title?: Title | null
    }
  }
}

/** One of the patient's own bookings. */
export type Appointment = {
  id: string
  kind: "visit" | "therapy_session"
  patient: Patient
  staff: Person
  starts_at: string
  status: "booked" | "checked_in" | (string & {})
  may_change: boolean
  /** Another doctor covers the visit, and the patient hasn't said whether to keep the day. */
  may_choose: boolean
}
