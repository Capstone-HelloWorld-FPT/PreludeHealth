import { complaintDue, formatShortDay } from "@/features/home"
import type {
  AnsweringRole,
  Complaint,
  ComplaintCategory,
  ToldVia,
} from "@/features/home"

export const categoryDescriptions: Record<ComplaintCategory, string> = {
  clinical: "Chuyên môn (khám, điều trị, tập luyện)",
  administrative: "Hành chính (lịch hẹn, thủ tục, chi phí, tài khoản)",
}

export const channelWays: Record<Complaint["channel"], string> = {
  app: "Qua ứng dụng",
  counter: "Tại quầy",
  phone: "Qua điện thoại",
}

export const channelNames: Record<Complaint["channel"], string> = {
  app: "Ứng dụng",
  counter: "Quầy lễ tân",
  phone: "Điện thoại",
}

export function wishText(via: ToldVia, contact: string | null | undefined) {
  if (via === "app") return "Ứng dụng"
  if (via === "phone") return `Điện thoại ${contact}`
  return contact
    ? `Văn bản, gửi tới: ${contact}`
    : "Văn bản, đến nhận tại quầy lễ tân"
}

export const answeringNames: Record<AnsweringRole, string> = {
  head: "Trưởng khoa",
  admin: "Quản trị của phòng khám",
  second_approver: "Người được giao trả lời thay",
  nobody: "Phòng khám",
}

export const movedTo: Record<AnsweringRole, string> = {
  head: "Chuyển cho Trưởng khoa",
  admin: "Chuyển cho Quản trị của phòng khám",
  second_approver: "Chuyển cho người được giao trả lời thay",
  nobody: "Phòng khám sẽ trả lời bằng văn bản",
}

export function receiverOf(category: ComplaintCategory) {
  if (category === "clinical") return "Trưởng khoa"
  return "Lễ tân và Quản trị của phòng khám"
}

export function answererOf(
  category: ComplaintCategory,
  isAboutHead: boolean,
  role?: AnsweringRole
) {
  if (role === "nobody") return "Phòng khám trả lời bằng văn bản"
  if (isAboutHead) return answeringNames.second_approver
  return category === "clinical" ? "Trưởng khoa" : answeringNames.admin
}

export function whatHappensNow(complaint: Complaint) {
  const { status, details, is_overdue: isOverdue } = complaint
  if (status === "answered") return "Phòng khám đã trả lời khiếu nại này."
  if (isOverdue) {
    const missed = formatShortDay(complaintDue(complaint)!)
    return `Phòng khám đã trễ hạn ngày ${missed} và phải báo bạn lý do cùng hạn trả lời mới.`
  }

  const due = formatShortDay(
    complaint.extended_due_on ?? complaint.answer_due_on
  )
  const role = details?.answering_role
  if (role === "nobody") {
    return `Phòng khám sẽ trả lời bạn bằng văn bản chậm nhất ngày ${due}.`
  }
  const answerer = role ? answeringNames[role] : "Phòng khám"
  if (complaint.extended_due_on) {
    return `${answerer} dời hạn trả lời tới ngày ${due}.`
  }
  if (status === "received") {
    const ackDue = formatShortDay(complaint.ack_due_on)
    return `Phòng khám sẽ báo bạn là đã nhận chậm nhất ngày ${ackDue}, rồi trả lời chậm nhất ngày ${due}.`
  }
  return `Bước tiếp theo: ${answerer} trả lời bạn chậm nhất ngày ${due}.`
}
