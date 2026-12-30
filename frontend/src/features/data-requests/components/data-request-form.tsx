import { useId, useState } from "react"
import type { FormEvent } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"
import {
  RequiredNote,
  Choice,
  FormError,
  Labelled,
  Loaded,
  clinicToday,
  useChange,
  ScrollingDialog,
  StillMissing,
  TickField,
  checkFields,
  popupFields,
} from "@/features/home"
import type { Access } from "@/features/home"
import { PatientPicker, patientQueries } from "@/features/patients"
import type { Patient } from "@/features/patients"

import { useRequestFields } from "./request-fields"

export function DataRequestForm({
  access,
  onClose,
}: {
  access: Access
  onClose: () => void
}) {
  const mayFindPatients = access.nodes.includes("patients.view")
  const [clientKey] = useState(() => crypto.randomUUID())
  const [subject, setSubject] = useState<"patient" | "account">(
    mayFindPatients ? "patient" : "account"
  )
  const [patient, setPatient] = useState<Patient | null>(null)
  const [requester, setRequester] = useState<"patient" | "representative">(
    "patient"
  )
  const [representativeId, setRepresentativeId] = useState<string | null>(null)
  const [email, setEmail] = useState("")
  const [receivedOn, setReceivedOn] = useState(clinicToday)
  const [isIdentityChecked, setIsIdentityChecked] = useState(false)
  const [dayId, emailId] = [useId(), useId()]
  const { body, fields } = useRequestFields()(subject)
  const record = useChange({ success: "Đã ghi yêu cầu.", onDone: onClose })

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!checkFields(event.currentTarget.elements)) return
    const who =
      subject === "account"
        ? { requester_kind: "account_owner", account_email: email.trim() }
        : {
            requester_kind: requester,
            patient_id: patient?.id,
            representative_id:
              requester === "representative" ? representativeId : undefined,
          }
    record.mutate({
      method: "POST",
      path: "/api/data-requests",
      body: {
        client_key: clientKey,
        ...body,
        ...who,
        received_on: receivedOn,
        is_identity_checked: isIdentityChecked,
      },
    })
  }

  return (
    <ScrollingDialog
      title="Ghi yêu cầu về dữ liệu"
      description={"Chỉ ghi sau khi đã xem giấy tờ của người đến yêu cầu."}
      onClose={onClose}
    >
      <form
        className={cn("space-y-4", popupFields)}
        noValidate
        onSubmit={submit}
      >
        <Choice
          label="Yêu cầu về dữ liệu của ai"
          options={
            (mayFindPatients
              ? { patient: "Người bệnh", account: "Tài khoản đã khóa" }
              : { account: "Tài khoản đã khóa" }) as Record<
              typeof subject,
              string
            >
          }
          value={subject}
          onChange={setSubject}
        />
        {subject === "patient" ? (
          <>
            <PatientPicker
              label="Người bệnh"
              error="Hãy tìm rồi chọn người bệnh."
              value={patient}
              onChange={(chosen) => {
                setPatient(chosen)
                setRepresentativeId(null)
              }}
            />
            <Choice
              label="Người đến yêu cầu"
              options={{
                patient: "Người bệnh",
                representative: "Người đại diện",
              }}
              value={requester}
              onChange={setRequester}
            />
            {requester === "representative" && patient && (
              <RepresentativeChoice
                patientId={patient.id}
                value={representativeId}
                onChange={setRepresentativeId}
              />
            )}
          </>
        ) : (
          <Labelled
            label="Email của tài khoản"
            htmlFor={emailId}
            hint="Tài khoản còn đăng nhập được thì chủ tài khoản tự gửi trong ứng dụng."
            error="Hãy nhập đúng email của tài khoản."
          >
            <Input
              id={emailId}
              type="email"
              required
              value={email}
              onChange={(event) => setEmail(event.target.value)}
            />
          </Labelled>
        )}
        {fields}
        <Labelled
          label="Ngày nhận yêu cầu"
          htmlFor={dayId}
          error="Hãy chọn ngày nhận, không sau hôm nay."
        >
          <Input
            id={dayId}
            type="date"
            required
            max={clinicToday()}
            value={receivedOn}
            onChange={(event) => setReceivedOn(event.target.value)}
          />
        </Labelled>
        <TickField
          className="px-3"
          checked={isIdentityChecked}
          onChange={setIsIdentityChecked}
          error="Hãy kiểm giấy tờ rồi đánh dấu ô này."
        >
          Đã kiểm giấy tờ của người yêu cầu
        </TickField>
        <FormError error={record.error} />
        <RequiredNote />
        <DialogFooter>
          <Button type="submit" disabled={record.isPending}>
            Lưu yêu cầu
          </Button>
        </DialogFooter>
      </form>
    </ScrollingDialog>
  )
}

function RepresentativeChoice({
  patientId,
  value,
  onChange,
}: {
  patientId: string
  value: string | null
  onChange: (id: string) => void
}) {
  const query = useQuery(patientQueries.representatives(patientId))

  return (
    <Loaded query={query}>
      {(representatives) => {
        const current = representatives.filter((it) => !it.ended_at)
        return current.length === 0 ? (
          <StillMissing
            label="Người đại diện"
            error="Hãy chọn Người bệnh ở trên, hoặc thêm người đại diện vào hồ sơ trước."
          >
            <p className="text-sm">Người bệnh chưa có người đại diện.</p>
          </StillMissing>
        ) : (
          <Choice
            label="Người đại diện"
            required
            name="representative"
            error="Hãy chọn người đại diện."
            options={Object.fromEntries(
              current.map((it) => [it.id, it.full_name])
            )}
            value={value}
            onChange={onChange}
          />
        )
      }}
    </Loaded>
  )
}
