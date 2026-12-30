import { dataRequestDue, formatShortDay } from "@/features/home"
import type {
  DataRequest,
  DataRequestAbout,
  DataRequestHandlerRole,
} from "@/features/home"

export const handlerRoleNames: Record<DataRequestHandlerRole, string> = {
  reception: "Lễ tân của phòng khám",
  main_doctor: "Bác sĩ chính của người bệnh",
  head: "Trưởng khoa (vì người bệnh chưa có bác sĩ chính)",
  admin: "Quản trị của phòng khám",
}

export const channelWays: Record<DataRequest["channel"], string> = {
  app: "Qua ứng dụng",
  counter: "Tại quầy",
}

export const channelNames: Record<DataRequest["channel"], string> = {
  app: "Ứng dụng",
  counter: "Quầy lễ tân",
}

export const asMainDoctor = (name: string) => `${name} (bác sĩ phụ trách chính)`

export function mainDoctorOf({ details }: DataRequest) {
  return details?.handler_role === "main_doctor" ? details.main_doctor : null
}

const deskReaders = "Lễ tân và Quản trị của phòng khám"

const mainDoctorOrHead = "Bác sĩ chính của người bệnh, chưa có thì Trưởng khoa"

const formAnswerers: Record<DataRequestAbout, string> = {
  administrative: handlerRoleNames.reception,
  clinical: mainDoctorOrHead,
  account: handlerRoleNames.admin,
  files: handlerRoleNames.admin,
}

export function receiverOf(
  about: DataRequestAbout,
  handler?: DataRequestHandlerRole,
  doctor?: string | null
) {
  if (about !== "clinical") return deskReaders
  if (doctor) return asMainDoctor(doctor)
  return handler ? handlerRoleNames[handler] : mainDoctorOrHead
}

export function answererOf(
  about: DataRequestAbout,
  handler?: DataRequestHandlerRole,
  doctor?: string | null
) {
  if (doctor) return asMainDoctor(doctor)
  return handler ? handlerRoleNames[handler] : formAnswerers[about]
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
  const doctor = mainDoctorOf(request)
  const who = doctor ? `Bác sĩ ${doctor}` : "phòng khám"
  if (status === "received") {
    const ackDue = formatShortDay(request.ack_due_on)
    return `Bước tiếp theo: ${who} báo cho bạn sẽ làm thế nào, chậm nhất ngày ${ackDue}.`
  }
  if (request.extended_due_on) {
    return `Phòng khám dời hạn làm xong tới ngày ${due}.`
  }
  return `Bước tiếp theo: ${who} làm xong và trả lời bạn chậm nhất ngày ${due}.`
}
