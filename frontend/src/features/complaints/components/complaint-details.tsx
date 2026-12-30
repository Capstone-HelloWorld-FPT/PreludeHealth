import { Link } from "@tanstack/react-router"

import { DialogSection, Fact, nameWithAge, titled } from "@/features/home"
import type { Complaint } from "@/features/home"

import { ComplaintHistory } from "./complaint-history"
import { wishText } from "./complaint-words"

type Details = NonNullable<Complaint["details"]>

export function ComplaintDetails({ complaint }: { complaint: Complaint }) {
  const details = complaint.details!
  const isAboutSomebodyElse =
    details.patient && !details.handling?.is_patient_sender

  return (
    <>
      <DialogSection
        title={
          isAboutSomebodyElse
            ? "Người gửi và người bệnh"
            : "Người gửi khiếu nại"
        }
      >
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
          isForStaff
        />
      </DialogSection>
    </>
  )
}

function People({
  category,
  details,
}: {
  category: Complaint["category"]
  details: Details
}) {
  const { patient, handling, sender_name: sender } = details
  const isSender = handling?.is_patient_sender

  return (
    <dl className="grid gap-3 sm:grid-cols-2">
      <Fact label="Người gửi khiếu nại">
        {patient && isSender
          ? nameWithAge(`${sender} (người bệnh)`, patient.date_of_birth)
          : sender}
      </Fact>
      <Fact label="Số điện thoại người gửi">
        {details.sender_phone ?? "Chưa ghi số điện thoại"}
      </Fact>
      <Fact label="Người gửi muốn nhận câu trả lời">
        {wishText(
          details.wanted_via,
          details.wanted_contact,
          "Người gửi chưa chọn"
        )}
      </Fact>
      {handling?.recorded_by && (
        <Fact label="Người ghi lại khiếu nại">
          {titled(handling.recorded_by, handling.recorded_by_title)}
        </Fact>
      )}
      {patient && !isSender && (
        <Fact label="Người bệnh">
          {nameWithAge(patient.full_name, patient.date_of_birth)}
        </Fact>
      )}
      {patient && handling && category === "clinical" && (
        <Fact label="Bác sĩ chính của người bệnh">
          {handling.main_doctor
            ? titled(handling.main_doctor, "doctor")
            : "Chưa có bác sĩ chính"}
        </Fact>
      )}
      {details.is_about_head && (
        <Fact label="Khiếu nại về chính Trưởng khoa">
          Đúng. Trưởng khoa không đọc được khiếu nại này.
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
