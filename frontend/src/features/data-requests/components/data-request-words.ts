import { dataRequestDue, formatShortDay } from "@/features/home"
import type {
  DataRequest,
  DataRequestAbout,
  DataRequestHandlerRole,
  ToldVia,
} from "@/features/home"

export const handlerRoleNames: Record<DataRequestHandlerRole, string> = {
  reception: "Lễ tân",
  main_doctor: "Bác sĩ chính của người bệnh",
  head: "Trưởng khoa (vì người bệnh chưa có bác sĩ chính)",
  admin: "Quản trị của phòng khám",
}

export const toldHow: Record<ToldVia, string> = {
  app: "trong ứng dụng",
  phone: "qua điện thoại",
  paper: "bằng giấy",
}

export const channelNames: Record<DataRequest["channel"], string> = {
  app: "Gửi trong ứng dụng",
  counter: "Gửi tại quầy",
}

const deskReaders = "Lễ tân và Quản trị của phòng khám."

const formReceivers: Record<DataRequestAbout, string> = {
  administrative: `${deskReaders} Lễ tân xử lý.`,
  clinical: "Bác sĩ chính của người bệnh, chưa có thì Trưởng khoa.",
  account: `${deskReaders} Quản trị xử lý.`,
  files: `${deskReaders} Quản trị xử lý.`,
}

export function receiverOf(
  about: DataRequestAbout,
  handler?: DataRequestHandlerRole
) {
  if (!handler) return formReceivers[about]
  if (about === "clinical") return handlerRoleNames[handler]
  return `${deskReaders} ${handlerRoleNames[handler]} xử lý.`
}

export function whoseData(details: NonNullable<DataRequest["details"]>) {
  if (details.account) return "Tài khoản đăng nhập của bạn"
  if (details.requester_kind === "patient") return "Hồ sơ người bệnh của bạn"
  return `Người bệnh ${details.patient?.full_name}, bạn là người đại diện`
}

export function whatHappensNow(request: DataRequest) {
  const { status, is_overdue: isOverdue } = request
  if (status === "answered") return "Phòng khám đã trả lời yêu cầu này."
  if (isOverdue) {
    const missed = formatShortDay(dataRequestDue(request)!)
    const owed = status === "received" ? "báo cách xử lý" : "trả lời bạn"
    return `Phòng khám đã trễ hạn ngày ${missed} và phải ${owed} ngay.`
  }

  const due = formatShortDay(request.extended_due_on ?? request.due_on)
  if (status === "received") {
    const ackDue = formatShortDay(request.ack_due_on)
    return `Bước tiếp theo: phòng khám báo cho bạn sẽ làm thế nào, chậm nhất ngày ${ackDue}.`
  }
  if (request.extended_due_on) {
    return `Phòng khám cần thêm thời gian và hẹn làm xong chậm nhất ngày ${due}.`
  }
  return `Bước tiếp theo: phòng khám làm xong và trả lời bạn chậm nhất ngày ${due}.`
}
