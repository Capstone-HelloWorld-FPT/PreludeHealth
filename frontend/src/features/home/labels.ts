import type {
  AffectedSide,
  CallTask,
  CloseReason,
  ClinicalStage,
  Complaint,
  ComplaintCategory,
  DataRequest,
  DataRequestAbout,
  DataRequestKind,
  DayEntry,
  DayStatus,
  ExerciseResult,
  Limb,
  StrokeType,
  Symptom,
  TherapyOrder,
  TimeStage,
  UnwellAlert,
} from "./types"

export const statusLabels: Record<DayStatus, string> = {
  booked: "Đã đặt",
  checked_in: "Đã đến",
  completed: "Hoàn thành",
  not_done: "Không thực hiện",
  missed: "Vắng",
  cancelled: "Đã hủy",
}

export const kindLabels: Record<DayEntry["kind"], string> = {
  first: "Khám lần đầu",
  follow_up: "Tái khám",
  review: "Khám đánh giá lại",
  therapy_session: "Buổi tập",
  assessment: "Lượng giá",
}

export const stageLabels: Record<ClinicalStage, string> = {
  flaccid: "Liệt mềm",
  spastic: "Liệt cứng",
  integration: "Hòa nhập",
}

export const limbLabels: Record<Limb, string> = {
  left_arm: "Tay trái",
  right_arm: "Tay phải",
  left_leg: "Chân trái",
  right_leg: "Chân phải",
}

export const timeStageLabels: Record<TimeStage, string> = {
  hyperacute: "Dưới 24 giờ",
  early_recovery: "Hồi phục sớm",
  late_recovery: "Hồi phục muộn",
  chronic: "Mạn tính",
}

export const strokeTypeLabels: Record<StrokeType, string> = {
  ischemic: "Nhồi máu não",
  hemorrhagic: "Xuất huyết não",
  unknown: "Chưa rõ",
}

export const sideLabels: Record<AffectedSide, string> = {
  left: "Trái",
  right: "Phải",
  bilateral: "Cả hai bên",
}

export const skillLabels: Record<TherapyOrder["skill"], string> = {
  physical: "Vật lý trị liệu",
  occupational: "Hoạt động trị liệu",
  speech: "Ngôn ngữ trị liệu",
}

export const callLabels: Record<CallTask["kind"], string> = {
  choose_day:
    "Có bác sĩ khám thay lịch khám này. Hỏi xem người bệnh có giữ ngày không.",
  rebook: "Tìm giờ hẹn mới cho người bệnh.",
  book_planned: "Tuần dự kiến đã có ca làm việc. Đặt lịch khám.",
  slot_free: "Khung giờ người bệnh đang chờ đã trống.",
  tell_change: "Thông báo thay đổi lịch hẹn cho người bệnh.",
  ask_why_cancelled: "Người bệnh hủy hoặc vắng nhiều lần. Hỏi lý do.",
  stop_exercising:
    "Lộ trình đang tạm dừng. Báo người bệnh ngừng tập cho đến khi bác sĩ khám lại.",
  sign_again:
    "Người bệnh đã tự quyết được. Mời người bệnh ký lại đồng ý điều trị.",
  find_representative:
    "Người bệnh chưa tự quyết được. Liên hệ gia đình để có người đại diện và giấy tờ.",
}

export const symptomLabels: Record<Symptom, string> = {
  face_droop: "Méo miệng một bên",
  weakness: "Yếu hoặc tê mới xuất hiện",
  speech: "Nói khó",
  chest_or_breath: "Đau ngực hoặc khó thở",
  faint_or_seizure: "Ngất hoặc co giật",
  choking: "Sặc, sau đó khó thở",
  fracture: "Té ngã, nghi gãy xương",
  confusion: "Lú lẫn đột ngột hoặc khó đánh thức",
  fall: "Té ngã",
  pain: "Đau tăng",
  dizziness: "Chóng mặt",
  fatigue: "Mệt, mỏi hơn thường ngày",
  other: "Triệu chứng khác",
}

export const alertLevelLabels: Record<UnwellAlert["level"], string> = {
  urgent: "Khẩn cấp",
  attention: "Cần chú ý",
  note: "Chỉ ghi nhận",
}

/** Each needs 113 at once. The API decides the same way. */
export const urgentSymptoms: Array<Symptom> = [
  "face_droop",
  "weakness",
  "speech",
  "chest_or_breath",
  "faint_or_seizure",
  "choking",
  "fracture",
  "confusion",
]

export const closeReasonLabels: Record<CloseReason, string> = {
  completed: "Đã hoàn thành",
  patient_stopped: "Người bệnh muốn dừng",
  lost_contact: "Không liên lạc được",
  doctor_stopped: "Bác sĩ không thể tiếp tục điều trị",
  condition_changed: "Đột quỵ mới hoặc phẫu thuật, bắt đầu lại",
  out_of_scope: "Ngoài phạm vi điều trị của phòng khám",
  transferred: "Chuyển sang phòng khám hoặc bệnh viện khác",
  deceased: "Đã qua đời",
}

export const resultLabels: Record<ExerciseResult, string> = {
  done: "Đã tập",
  partial: "Tập một phần",
  not_done: "Chưa tập",
}

export const complaintCategoryLabels: Record<ComplaintCategory, string> = {
  clinical: "Chuyên môn",
  administrative: "Hành chính",
}

export const complaintStatusLabels: Record<Complaint["status"], string> = {
  received: "Mới nhận",
  acknowledged: "Đang xử lý",
  answered: "Đã trả lời",
}

export const dataRequestKindLabels: Record<DataRequestKind, string> = {
  access: "Xem dữ liệu",
  correct: "Sửa dữ liệu",
  provide: "Cung cấp bản sao",
  restrict: "Hạn chế việc dùng dữ liệu",
  object: "Phản đối việc dùng dữ liệu",
  erase: "Xóa dữ liệu",
}

export const dataRequestAboutLabels: Record<DataRequestAbout, string> = {
  administrative: "Thông tin hành chính",
  clinical: "Hồ sơ khám và điều trị",
  account: "Tài khoản đăng nhập",
  files: "Ảnh và tệp",
}

export const dataRequestStatusLabels: Record<DataRequest["status"], string> = {
  received: "Mới nhận",
  in_progress: "Đang xử lý",
  answered: "Đã trả lời",
}

export function patientsLabel(permissions: Array<string>) {
  if (permissions.includes("patients.view")) return "Danh sách người bệnh"
  if (permissions.includes("patients.roadmaps.view"))
    return "Người bệnh của tôi"
  return "Người bệnh"
}
