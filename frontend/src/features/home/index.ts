export { HomePage } from "./components/home-page"

// What the other pages of the clinic's daily work share with the home page.
export {
  errorMessage,
  homeKeys,
  homeQueries,
  retry,
  useChange,
} from "./api/home"
export {
  addDays,
  ageOf,
  clinicToday,
  dayOf,
  formatBirthDate,
  formatDateParts,
  formatDay,
  formatMoment,
  formatShortDay,
  formatTime,
  mondayOf,
  nameWithAge,
  timeLeft,
  toInstant,
} from "./clinic-time"
export { AiSuggestion, DroppedSuggestions } from "./components/ai-suggestion"
export { Choice } from "./components/choice"
export { complaintDue } from "./complaint-due"
export { dataRequestDue } from "./data-request-due"
export { DateToolbar } from "./components/date-toolbar"
export { AnswerBox, DialogSection } from "./components/dialog-section"
export { BackButton, BackLink } from "./components/back-button"
export { OpenableRow } from "./components/openable-row"
export { ScrollingDialog } from "./components/scrolling-dialog"
export { StepBar } from "./components/step-bar"
export { Timeline } from "./components/timeline"
export type { Step } from "./steps"
export { RequiredNote } from "./components/required-note"
export { afterEverything, sendingEntry, timelineEntry } from "./timeline"
export { titled } from "./titles"
export type { TimelineEntry } from "./timeline"
export { Group, GroupNote } from "./components/group"
export { Labelled } from "./components/labelled"
export { FieldCheck } from "./components/field-check"
export { StillMissing } from "./components/still-missing"
export { TickField } from "./components/tick-field"
export { checkFields } from "./field-check"
export { Fact, FormError, Loaded, TextField } from "./components/tasks/parts"
export {
  LoadFailure,
  StepForm,
  popupFields,
  toldViaLabels,
  toldWays,
  ToldNote,
  useToldVia,
} from "./components/step-form"
export { WorkPage } from "./components/work-page"
export { ReportButton } from "./components/unwell"
export { TaskDialog } from "./components/tasks/task-dialog"
export {
  alertLevelLabels,
  closeReasonLabels,
  complaintCategoryLabels,
  complaintStatusLabels,
  dataRequestAboutLabels,
  dataRequestKindLabels,
  dataRequestStatusLabels,
  kindLabels,
  limbLabels,
  patientsLabel,
  resultLabels,
  sideLabels,
  skillLabels,
  stageLabels,
  strokeTypeLabels,
  symptomLabels,
  timeStageLabels,
  urgentSymptoms,
} from "./labels"
export type {
  Access,
  AffectedSide,
  AnsweringRole,
  ClinicProfile,
  ClinicalStage,
  CloseReason,
  Closure,
  Complaint,
  ComplaintAction,
  ComplaintCategory,
  DataRequest,
  DataRequestAbout,
  DataRequestAction,
  DataRequestHandler,
  DataRequestHandlerRole,
  DataRequestKind,
  DataRequestOutcome,
  DroppedSuggestion,
  ExerciseResult,
  Limb,
  Person,
  StrokeType,
  Symptom,
  TherapyOrder,
  TimeStage,
  Title,
  ToldVia,
  UnwellAlert,
  Visit,
} from "./types"
export { toldNote } from "./told-notes"
