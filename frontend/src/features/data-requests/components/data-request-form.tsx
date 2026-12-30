import { useId, useState } from "react"
import type { FormEvent } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import {
  Choice,
  FormError,
  Labelled,
  Loaded,
  clinicToday,
  useChange,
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

  const isWho =
    subject === "account"
      ? email.trim() !== ""
      : patient !== null &&
        (requester === "patient" || representativeId !== null)
  const isComplete = body && isWho && isIdentityChecked

  const submit = (event: FormEvent) => {
    event.preventDefault()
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
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-xl">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Ghi yêu cầu về dữ liệu</DialogTitle>
          <DialogDescription>
            Chỉ ghi sau khi đã xem giấy tờ của người đến yêu cầu.
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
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
          <Labelled label="Ngày nhận yêu cầu" htmlFor={dayId}>
            <Input
              id={dayId}
              type="date"
              required
              max={clinicToday()}
              value={receivedOn}
              onChange={(event) => setReceivedOn(event.target.value)}
            />
          </Labelled>
          <label className="flex cursor-pointer items-center gap-3 px-3 text-sm">
            <Checkbox
              checked={isIdentityChecked}
              onCheckedChange={setIsIdentityChecked}
            />
            Đã kiểm giấy tờ của người yêu cầu
          </label>
          <FormError error={record.error} />
          <DialogFooter>
            <Button type="submit" disabled={record.isPending || !isComplete}>
              Lưu yêu cầu
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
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
          <p className="px-3 text-sm">Người bệnh chưa có người đại diện.</p>
        ) : (
          <Choice
            label="Người đại diện"
            required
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
