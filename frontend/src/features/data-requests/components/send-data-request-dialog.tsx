import { useId, useState } from "react"
import type { FormEvent } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import { cn } from "@/lib/utils"
import {
  RequiredNote,
  FormError,
  Labelled,
  useChange,
  ScrollingDialog,
  checkFields,
  popupFields,
} from "@/features/home"

import type { AskOptions } from "../api/data-requests"
import { BeforeSending } from "./before-sending"
import { useRequestFields } from "./request-fields"

const ACCOUNT = "account"

export function SendDataRequestDialog({
  options,
  isCorrectingName = false,
  onClose,
}: {
  options: AskOptions
  isCorrectingName?: boolean
  onClose: () => void
}) {
  const { patients } = options
  const [clientKey] = useState(() => crypto.randomUUID())
  const [whose, setWhose] = useState(patients[0]?.patient.id ?? ACCOUNT)
  const whoseId = useId()
  const isAccount = whose === ACCOUNT
  const { chosen, body, fields } = useRequestFields(
    isCorrectingName ? { kind: "correct", about: "administrative" } : undefined
  )(isAccount ? "account" : "patient")
  const send = useChange({
    success: "Phòng khám đã nhận yêu cầu của bạn.",
    onDone: onClose,
  })

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!checkFields(event.currentTarget.elements)) return
    send.mutate({
      method: "POST",
      path: "/api/me/data-requests",
      body: {
        client_key: clientKey,
        ...body,
        patient_id: isAccount ? undefined : whose,
      },
    })
  }

  return (
    <ScrollingDialog
      title={
        isCorrectingName
          ? "Báo sai họ tên, ngày sinh"
          : "Yêu cầu về dữ liệu cá nhân"
      }
      description={
        isCorrectingName
          ? "Ghi thông tin đúng. Phòng khám đối chiếu giấy tờ rồi sửa."
          : 'Đọc phần "Sau khi bạn gửi" để biết ai nhận và bao giờ xong.'
      }
      onClose={onClose}
    >
      <form
        className={cn("space-y-4", popupFields)}
        noValidate
        onSubmit={submit}
      >
        <Labelled label="Yêu cầu về dữ liệu của ai" htmlFor={whoseId}>
          <NativeSelect
            id={whoseId}
            className="w-full"
            value={whose}
            onChange={(event) => setWhose(event.target.value)}
          >
            {patients.map(({ patient, requester_kind }) => (
              <NativeSelectOption key={patient.id} value={patient.id}>
                {requester_kind === "patient"
                  ? "Hồ sơ người bệnh của tôi"
                  : patient.full_name}
              </NativeSelectOption>
            ))}
            {!isCorrectingName && (
              <NativeSelectOption value={ACCOUNT}>
                Tài khoản của tôi
              </NativeSelectOption>
            )}
          </NativeSelect>
        </Labelled>
        {fields}
        <BeforeSending
          kind={chosen.kind}
          about={chosen.about}
          deadlines={options}
          doctor={
            patients.find(({ patient }) => patient.id === whose)?.main_doctor
          }
        />
        <FormError error={send.error} />
        <RequiredNote />
        <DialogFooter>
          <Button type="submit" disabled={send.isPending}>
            Gửi yêu cầu
          </Button>
        </DialogFooter>
      </form>
    </ScrollingDialog>
  )
}
