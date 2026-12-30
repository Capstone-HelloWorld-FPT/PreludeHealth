import { useId, useState } from "react"
import type { FormEvent } from "react"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"
import {
  RequiredNote,
  Choice,
  FormError,
  Labelled,
  TextField,
  clinicToday,
  useChange,
  ScrollingDialog,
  checkFields,
  popupFields,
} from "@/features/home"
import type { Access, ComplaintCategory } from "@/features/home"
import { PatientPicker } from "@/features/patients"
import type { Patient } from "@/features/patients"

import { AnswerWishFields, answerNotes, noWish, wishBody } from "./answer-wish"
import { CategoryFields, yesNoLabels } from "./shared"
import type { YesNo } from "./shared"

export function ComplaintForm({
  access,
  onClose,
}: {
  access: Access
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [channel, setChannel] = useState<"counter" | "phone">("counter")
  const [receivedOn, setReceivedOn] = useState(clinicToday)
  const [category, setCategory] = useState<ComplaintCategory | null>(null)
  const [aboutHead, setAboutHead] = useState<YesNo | null>(null)
  const [name, setName] = useState("")
  const [phone, setPhone] = useState("")
  const [patient, setPatient] = useState<Patient | null>(null)
  const [content, setContent] = useState("")
  const [wish, setWish] = useState(noWish)
  const [acknowledged, setAcknowledged] = useState<YesNo>("yes")
  const [dayId, nameId, phoneId] = [useId(), useId(), useId()]
  const record = useChange({ success: "Đã ghi khiếu nại.", onDone: onClose })
  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!checkFields(event.currentTarget.elements)) return
    record.mutate({
      method: "POST",
      path: "/api/complaints",
      body: {
        client_key: clientKey,
        channel,
        category,
        is_about_head: aboutHead === "yes",
        sender_name: name,
        sender_phone: phone.trim() || null,
        patient_id: patient?.id,
        content,
        ...wishBody(wish, phone),
        received_on: receivedOn,
        is_acknowledged: acknowledged === "yes",
      },
    })
  }

  return (
    <ScrollingDialog
      title="Ghi khiếu nại"
      description={
        "Trưởng khoa trả lời khiếu nại chuyên môn. Quản trị trả lời khiếu nại hành chính."
      }
      onClose={onClose}
    >
      <form
        className={cn("space-y-4", popupFields)}
        noValidate
        onSubmit={submit}
      >
        <Choice
          label="Nhận khiếu nại qua"
          options={{ counter: "Tại quầy", phone: "Điện thoại" }}
          value={channel}
          onChange={setChannel}
        />
        <Labelled
          label="Ngày nhận khiếu nại"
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
        <CategoryFields
          isForStaff
          category={category}
          aboutHead={aboutHead}
          onCategory={setCategory}
          onAboutHead={setAboutHead}
        />
        <div className="grid gap-3 sm:grid-cols-2">
          <Labelled
            label="Họ tên người khiếu nại"
            htmlFor={nameId}
            error="Hãy nhập họ tên người khiếu nại."
          >
            <Input
              id={nameId}
              required
              pattern=".*\S.*"
              maxLength={200}
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Labelled>
          <Labelled
            label="Số điện thoại người khiếu nại (nếu có)"
            htmlFor={phoneId}
          >
            <Input
              id={phoneId}
              type="tel"
              maxLength={20}
              value={phone}
              onChange={(event) => setPhone(event.target.value)}
            />
          </Labelled>
        </div>
        {access.nodes.includes("patients.view") && (
          <PatientPicker
            label="Người bệnh liên quan (nếu có)"
            value={patient}
            onChange={setPatient}
          />
        )}
        <TextField
          label="Nội dung khiếu nại"
          required
          error="Hãy nhập nội dung khiếu nại."
          value={content}
          onChange={setContent}
        />
        <AnswerWishFields
          isForStaff
          wish={wish}
          onChange={setWish}
          knownPhone={phone}
          notes={answerNotes.desk}
        />
        <Choice
          label="Đã báo cho người khiếu nại là phòng khám đã nhận chưa?"
          options={yesNoLabels}
          value={acknowledged}
          onChange={setAcknowledged}
        />
        <FormError error={record.error} />
        <RequiredNote />
        <DialogFooter>
          <Button type="submit" disabled={record.isPending}>
            Lưu khiếu nại
          </Button>
        </DialogFooter>
      </form>
    </ScrollingDialog>
  )
}
