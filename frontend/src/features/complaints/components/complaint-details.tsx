import { Link } from "@tanstack/react-router"

import { DialogSection, Fact, ageOf } from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintHistory } from "./complaint-history"
import { staffAnswererNames } from "./complaint-words"

type Details = NonNullable<Complaint["details"]>

export function ComplaintDetails({ complaint }: { complaint: Complaint }) {
  const details = complaint.details!

  return (
    <>
      <DialogSection title="Người gửi và người bệnh">
        <People category={complaint.category} details={details} />
      </DialogSection>
      <DialogSection title="Nội dung khiếu nại">
        <p className="whitespace-pre-wrap">{details.content}</p>
      </DialogSection>
      {details.answer && (
        <DialogSection title="Câu trả lời đã gửi">
          <p className="whitespace-pre-wrap">{details.answer}</p>
        </DialogSection>
      )}
      <DialogSection title="Quá trình xử lý">
        <ComplaintHistory
          complaint={complaint}
          label="Quá trình xử lý"
          names={staffAnswererNames}
          recordedBy={details.handling?.recorded_by}
        />
      </DialogSection>
    </>
  )
}

function patientText(patient: NonNullable<Details["patient"]>, name: string) {
  const born = patient.date_of_birth
  return born ? `${name}, ${ageOf(born)} tuổi` : `${name}, chưa ghi ngày sinh`
}

function People({
  category,
  details,
}: {
  category: Complaint["category"]
  details: Details
}) {
  const { patient, handling, sender_phone: phone } = details
  const source = handling?.is_phone_from_record
    ? " (theo hồ sơ ở phòng khám)"
    : ""

  return (
    <dl className="grid gap-3 sm:grid-cols-2">
      <Fact label="Người gửi khiếu nại">{details.sender_name}</Fact>
      <Fact label="Số điện thoại người gửi">
        {phone ? `${phone}${source}` : "Chưa ghi số điện thoại"}
      </Fact>
      {patient && (
        <Fact label="Người bệnh">
          {patientText(
            patient,
            handling?.is_patient_sender ? "Chính người gửi" : patient.full_name
          )}
        </Fact>
      )}
      {patient && handling && category === "clinical" && (
        <Fact label="Bác sĩ chính của người bệnh">
          {handling.main_doctor ?? "Chưa có bác sĩ chính"}
        </Fact>
      )}
      {details.is_about_head && (
        <Fact label="Khiếu nại về chính Trưởng khoa">
          Có, Trưởng khoa không đọc được
        </Fact>
      )}
      {patient && handling?.can_open_record && (
        <div className="sm:col-span-2">
          <Link
            to="/patients/$patientId"
            params={{ patientId: patient.id }}
            className="font-medium underline underline-offset-4"
          >
            Mở hồ sơ người bệnh
          </Link>
        </div>
      )}
    </dl>
  )
}
