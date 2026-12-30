import { complaintDue, formatShortDay } from "@/features/home"
import type {
  AnsweringRole,
  Complaint,
  ComplaintCategory,
  ToldVia,
} from "@/features/home"

export const answererNames: Record<AnsweringRole, string> = {
  head: "Trưởng khoa",
  admin: "Quản trị của phòng khám",
  second_approver: "Người duyệt thứ hai (không phải Trưởng khoa)",
  nobody: "Không ai trong ứng dụng, phòng khám trả lời bằng văn bản",
}

export const categoryDescriptions: Record<ComplaintCategory, string> = {
  clinical: "Chuyên môn: việc khám, điều trị và tập luyện",
  administrative: "Hành chính: lịch hẹn, thủ tục, chi phí và cách đón tiếp",
}

export const toldHow: Record<ToldVia, string> = {
  app: "trong ứng dụng",
  phone: "qua điện thoại",
  paper: "bằng giấy",
}

export const channelNames: Record<Complaint["channel"], string> = {
  app: "Gửi trong ứng dụng",
  counter: "Gửi tại quầy",
  phone: "Gửi qua điện thoại",
}

const systemAccount = "Tài khoản quản trị cao nhất của hệ thống"

const limitedView =
  "Lễ tân và Quản trị chỉ thấy loại khiếu nại, hạn và trạng thái, không đọc được nội dung."

export function readersOf(category: ComplaintCategory, isAboutHead: boolean) {
  if (isAboutHead) {
    return {
      readers: [
        "Bạn",
        "Người duyệt thứ hai, nếu phòng khám có người này",
        systemAccount,
      ],
      note: `Trưởng khoa không đọc được. ${limitedView}`,
    }
  }
  if (category === "clinical") {
    return {
      readers: ["Bạn", "Trưởng khoa, người trả lời bạn", systemAccount],
      note: limitedView,
    }
  }
  return {
    readers: ["Bạn", "Quản trị, người trả lời bạn", "Lễ tân", systemAccount],
    note: "",
  }
}

export function whatHappensNow(complaint: Complaint) {
  const { status, details, is_overdue: isOverdue } = complaint
  if (status === "answered") return "Phòng khám đã trả lời khiếu nại này."
  if (isOverdue) {
    const missed = formatShortDay(complaintDue(complaint)!)
    return `Phòng khám đã trễ hạn ngày ${missed} và phải báo bạn lý do cùng ngày trả lời mới.`
  }

  const due = formatShortDay(
    complaint.extended_due_on ?? complaint.answer_due_on
  )
  const role = details?.answering_role
  if (role === "nobody") {
    return `Không ai trong ứng dụng được trả lời khiếu nại này. Phòng khám sẽ trả lời bạn bằng văn bản chậm nhất ngày ${due}.`
  }
  const answerer = role ? answererNames[role] : "Phòng khám"
  if (complaint.extended_due_on) {
    return `${answerer} cần thêm thời gian và hẹn trả lời bạn chậm nhất ngày ${due}.`
  }
  if (status === "received") {
    const ackDue = formatShortDay(complaint.ack_due_on)
    return `Phòng khám sẽ báo bạn là đã nhận chậm nhất ngày ${ackDue}, rồi trả lời chậm nhất ngày ${due}.`
  }
  return `Bước tiếp theo: ${answerer} trả lời bạn chậm nhất ngày ${due}.`
}
