import {
  Fact,
  clinicToday,
  dayOf,
  formatBirthDate,
  formatShortDay,
  formatTime,
  kindLabels,
  titled,
} from "@/features/home"

import { openEpisode } from "../api/patients"
import type { AppointmentNote, DecisionMaker, Patient } from "../api/patients"
import { deciderOf } from "../decider"

const fullDayOf = (instant: string) => formatBirthDate(dayOf(instant))

function statusOf(patient: Patient) {
  const open = openEpisode(patient)
  if (open?.is_closing) return "Sắp kết thúc điều trị"
  if (open?.hospitalized_at) return "Đang nằm viện, tạm ngưng tập"
  if (open?.doctor) return `Đang điều trị từ ${fullDayOf(open.admitted_at)}`
  const ended = patient.episodes.find(({ status }) => status === "discharged")
  if (!open && ended?.closed_at) {
    return `Đã kết thúc điều trị ngày ${fullDayOf(ended.closed_at)}`
  }
  return "Chưa có bác sĩ chính"
}

function appUseOf(patient: Patient) {
  const { uses_app: usesApp, has_account: hasAccount } = patient
  if (!usesApp) return "Không dùng"
  if (patient.is_awaiting_activation) return "Chờ người bệnh kích hoạt"
  return hasAccount ? "Đang dùng" : "Đã đồng ý, chưa có tài khoản"
}

function appointmentText({ kind, starts_at, staff }: AppointmentNote) {
  const day = dayOf(starts_at)
  const isThisYear = day.slice(0, 4) === clinicToday().slice(0, 4)
  const date = isThisYear ? formatShortDay(day) : formatBirthDate(day)
  const title = kind === "therapy_session" ? "therapist" : "doctor"
  return `${kindLabels[kind]}, ${formatTime(starts_at)} ngày ${date}, ${titled(staff.full_name, title)}`
}

function Phone({ number }: { number: string }) {
  return (
    <a className="hover:underline" href={`tel:${number}`}>
      {number}
    </a>
  )
}

export function PatientFacts({
  patient,
  detail,
}: {
  patient: Patient
  detail?: Patient
}) {
  const doctor = openEpisode(patient)?.doctor
  const decider = detail?.decision_maker
  const appointments = detail?.appointments
  const { contact_name: contact, contact_kind: contactKind } = patient

  return (
    <dl className="grid gap-x-4 gap-y-3 text-sm sm:grid-cols-2">
      <Fact label="Tình trạng">{statusOf(patient)}</Fact>
      <Fact label="Bác sĩ chính">
        {doctor ? titled(doctor.full_name, "doctor") : "Chưa có"}
      </Fact>
      <Fact label="Số điện thoại">
        {patient.phone ? <Phone number={patient.phone} /> : "Chưa có"}
      </Fact>
      {appointments && (
        <>
          <Fact label="Lịch hẹn sắp tới">
            {appointments.next
              ? appointmentText(appointments.next)
              : "Chưa có lịch hẹn"}
          </Fact>
          <Fact label="Lần đến gần nhất">
            {appointments.last
              ? appointmentText(appointments.last)
              : "Chưa đến lần nào"}
          </Fact>
        </>
      )}
      <Fact label="Người quyết định điều trị">
        {decider ? <Decider decider={decider} /> : (contact ?? "Người bệnh")}
      </Fact>
      {decider && contact && contact !== decider.name && (
        <Fact label="Người liên hệ">
          {contact} (
          {contactKind === "volunteer"
            ? "người giúp, chỉ liên lạc"
            : "người nhà"}
          )
        </Fact>
      )}
      {decider?.is_capacity_pending && (
        <Fact label="Khả năng tự quyết">Đang chờ bác sĩ đánh giá</Fact>
      )}
      <Fact label="Dùng ứng dụng">{appUseOf(detail ?? patient)}</Fact>
      {detail?.account_email && (
        <Fact label="Email đăng nhập">
          <span className="break-all">{detail.account_email}</span>
        </Fact>
      )}
    </dl>
  )
}

function Decider({ decider }: { decider: DecisionMaker }) {
  return (
    <>
      {deciderOf(decider)}
      {decider.relationship && (
        <span className="block">Quan hệ: {decider.relationship}</span>
      )}
      {decider.phone && (
        <span className="block">
          <Phone number={decider.phone} />
        </span>
      )}
    </>
  )
}
