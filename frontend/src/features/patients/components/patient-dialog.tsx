import { useState } from "react"
import type { ReactNode } from "react"

import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { ChangeEmailDialog } from "@/features/auth"
import {
  BackButton,
  FormError,
  ageOf,
  formatBirthDate,
  useChange,
} from "@/features/home"

import { openEpisode, patientQueries } from "../api/patients"
import type { Patient, Sex } from "../api/patients"
import { BookForm } from "./book-form"
import { DetailsForm } from "./details-form"
import { DoctorForm } from "./doctor-form"
import { PatientFacts } from "./patient-facts"
import { RepresentativeForm } from "./representative-form"
import { TherapyForm } from "./therapy-form"

type Step =
  "details" | "edit" | "doctor" | "book" | "therapy" | "representative"

const titles: Record<Exclude<Step, "details">, string> = {
  edit: "Sửa thông tin",
  doctor: "Chọn bác sĩ chính",
  book: "Đặt lịch khám",
  therapy: "Đặt buổi tập",
  representative: "Người đại diện",
}

const sexLabels: Record<Sex, string> = {
  male: "Nam",
  female: "Nữ",
  intersex: "Liên giới tính",
}

/**
 * One patient, and the next thing to do for them. Without a patient it registers
 * one, then goes on to their doctor and first visit.
 */
export function PatientDialog({
  patient: shown,
  nodes,
  onClose,
}: {
  patient: Patient | null
  nodes: Array<string>
  onClose: () => void
}) {
  const [step, setStep] = useState<Step>("details")
  const [isChangingEmail, setChangingEmail] = useState(false)
  const [stopReason, setStopReason] = useState<string | null>(null)
  // What the last change answered, until the list has loaded it too.
  const [changed, setChanged] = useState<Patient | null>(null)
  const patient = changed ?? shown
  const detail = useQuery({
    ...patientQueries.detail(patient?.id ?? ""),
    enabled: patient !== null,
  })
  const decider = detail.data?.decision_maker
  const flag = useChange({
    success: "Đã nhờ bác sĩ đánh giá khả năng tự quyết.",
  })
  const sendLink = useChange({ success: "Đã gửi email đặt mật khẩu." })
  const goOn = useChange({
    success: "Đợt điều trị tiếp tục.",
    onDone: onClose,
  })

  const mayAssign = nodes.includes("appointments.staff.assign")
  const seesRecord =
    nodes.includes("patients.roadmaps.view") ||
    nodes.includes("patients.roadmaps.view_all")
  const mayBook =
    nodes.includes("appointments.manage") ||
    nodes.includes("patients.visits.manage")

  if (!patient) {
    return (
      <Frame title="Thêm người bệnh" onClose={onClose}>
        <DetailsForm
          onDone={(registered) => {
            setChanged(registered)
            if (mayAssign) setStep("doctor")
          }}
        />
      </Frame>
    )
  }

  const episode = openEpisode(patient)
  const books = episode && !episode.is_closing
  const back = () => {
    setStopReason(null)
    setStep("details")
  }
  const isAdult = !patient.date_of_birth || ageOf(patient.date_of_birth) >= 18
  const about = [
    patient.date_of_birth &&
      `${ageOf(patient.date_of_birth)} tuổi · ${formatBirthDate(patient.date_of_birth)}`,
    patient.biological_sex && sexLabels[patient.biological_sex],
  ]
    .filter(Boolean)
    .join(" · ")

  if (step !== "details") {
    return (
      <Frame
        title={titles[step]}
        description={patient.full_name}
        onBack={stopReason === null ? back : () => setStopReason(null)}
        onClose={onClose}
      >
        {step === "edit" && (
          <DetailsForm
            patient={detail.data ?? patient}
            onDone={(saved) => {
              setChanged(saved)
              back()
            }}
          />
        )}
        {step === "doctor" && (
          <DoctorForm
            patient={patient}
            onDone={(treated) => {
              setChanged(treated)
              setStep(mayBook ? "book" : "details")
            }}
          />
        )}
        {step === "representative" && (
          <RepresentativeForm
            patient={patient}
            stopReason={stopReason}
            onStopReason={setStopReason}
            onDone={back}
          />
        )}
        {step === "book" && <BookForm patient={patient} onDone={onClose} />}
        {step === "therapy" && episode && (
          <TherapyForm episodeId={episode.id} onDone={onClose} />
        )}
      </Frame>
    )
  }

  return (
    <Frame title={patient.full_name} description={about} onClose={onClose}>
      <PatientFacts patient={patient} detail={detail.data} />
      <FormError error={goOn.error ?? flag.error ?? sendLink.error} />
      <DialogFooter className="sm:flex-wrap">
        {nodes.includes("patients.update") && (
          <Button variant="outline" onClick={() => setStep("edit")}>
            Sửa
          </Button>
        )}
        {nodes.includes("patients.update") && (
          <Button variant="outline" onClick={() => setStep("representative")}>
            Người đại diện
          </Button>
        )}
        {nodes.includes("patients.update") && patient.has_account && (
          <Button
            variant="outline"
            disabled={sendLink.isPending}
            onClick={() =>
              sendLink.mutate({
                method: "POST",
                path: `/api/patients/${patient.id}/password-links`,
              })
            }
          >
            {detail.data?.is_awaiting_activation
              ? "Gửi lại email kích hoạt"
              : "Gửi đường dẫn đặt lại mật khẩu"}
          </Button>
        )}
        {nodes.includes("patients.update") && patient.has_account && (
          <Button variant="outline" onClick={() => setChangingEmail(true)}>
            Đổi email đăng nhập
          </Button>
        )}
        {nodes.includes("patients.update") &&
          isAdult &&
          decider &&
          !decider.is_capacity_pending && (
            <Button
              variant="outline"
              disabled={flag.isPending}
              onClick={() =>
                flag.mutate({
                  method: "PUT",
                  path: `/api/patients/${patient.id}/capacity-flag`,
                })
              }
            >
              Nhờ bác sĩ đánh giá khả năng tự quyết
            </Button>
          )}
        {episode && seesRecord && (
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <Link
                to="/patients/$patientId"
                params={{ patientId: patient.id }}
              />
            }
          >
            Mở hồ sơ
          </Button>
        )}
        {episode?.is_closing && nodes.includes("appointments.manage") && (
          <Button
            disabled={goOn.isPending}
            onClick={() =>
              goOn.mutate({
                method: "DELETE",
                path: `/api/episodes/${episode.id}/closure`,
              })
            }
          >
            Đã quay lại
          </Button>
        )}
        {books && nodes.includes("appointments.manage") && mayAssign && (
          <Button variant="outline" onClick={() => setStep("therapy")}>
            Đặt buổi tập
          </Button>
        )}
        {!episode && mayAssign && (
          <Button onClick={() => setStep("doctor")}>Chọn bác sĩ</Button>
        )}
        {books && mayBook && (
          <Button onClick={() => setStep("book")}>Đặt lịch khám</Button>
        )}
      </DialogFooter>
      <ChangeEmailDialog
        name={patient.full_name}
        path={`/api/patients/${patient.id}/email-changes`}
        isAwaitingActivation={detail.data?.is_awaiting_activation}
        open={isChangingEmail}
        onOpenChange={setChangingEmail}
      />
    </Frame>
  )
}

function Frame({
  title,
  description,
  onBack,
  onClose,
  children,
}: {
  title: string
  description?: string
  onBack?: () => void
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader className="pr-8">
          {onBack && <BackButton onBack={onBack} />}
          <DialogTitle className="text-lg">{title}</DialogTitle>
          {description && <DialogDescription>{description}</DialogDescription>}
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}
