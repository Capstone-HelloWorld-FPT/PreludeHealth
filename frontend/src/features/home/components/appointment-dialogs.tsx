import { useId, useState } from "react"
import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { useChange } from "../api/home"
import { clinicToday, formatMoment } from "../clinic-time"
import type { Appointment } from "../types"
import { Labelled } from "./labelled"
import { FormError, TextField } from "./tasks/parts"

type Props = { appointment: Appointment; onClose: () => void }

function AppointmentDialog({
  title,
  description,
  onClose,
  children,
}: {
  title: string
  description: string
  onClose: () => void
  children: ReactNode
}) {
  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent>
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{title}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
        {children}
      </DialogContent>
    </Dialog>
  )
}

export function CancelDialog({ appointment, onClose }: Props) {
  const id = useId()
  const [reason, setReason] = useState("busy")
  const [note, setNote] = useState("")
  const cancel = useChange({
    success: "Đã hủy lịch hẹn của bạn.",
    onDone: onClose,
  })
  const path =
    appointment.kind === "visit" ? "/api/visits" : "/api/therapy-sessions"

  return (
    <AppointmentDialog
      title="Hủy lịch hẹn này?"
      description={`${formatMoment(appointment.starts_at)} với ${appointment.staff.full_name}`}
      onClose={onClose}
    >
      <Labelled label="Lý do" htmlFor={id}>
        <NativeSelect
          id={id}
          className="w-full"
          value={reason}
          onChange={(event) => setReason(event.target.value)}
        >
          <NativeSelectOption value="busy">Tôi bận</NativeSelectOption>
          <NativeSelectOption value="health">
            Tôi thấy không ổn
          </NativeSelectOption>
          <NativeSelectOption value="transport">
            Tôi không đến được
          </NativeSelectOption>
          <NativeSelectOption value="other">Lý do khác</NativeSelectOption>
        </NativeSelect>
      </Labelled>
      <TextField
        label="Ghi chú thêm (không bắt buộc)"
        value={note}
        onChange={setNote}
      />
      <FormError error={cancel.error} />
      <DialogFooter>
        <Button variant="outline" onClick={onClose}>
          Giữ lịch
        </Button>
        <Button
          variant="destructive"
          disabled={cancel.isPending}
          onClick={() =>
            cancel.mutate({
              method: "PUT",
              path: `${path}/${appointment.id}/cancellation`,
              body: { reason, note: note.trim() || undefined },
            })
          }
        >
          Hủy lịch hẹn
        </Button>
      </DialogFooter>
    </AppointmentDialog>
  )
}

export function AnotherDayDialog({ appointment, onClose }: Props) {
  const id = useId()
  // The same key when it is sent again, so nobody waits twice.
  const [clientKey] = useState(() => crypto.randomUUID())
  const [from, setFrom] = useState(clinicToday())
  const [until, setUntil] = useState("")
  const ask = useChange({
    success: "Phòng khám sẽ gọi cho bạn khi có khung giờ trống.",
    onDone: onClose,
  })

  return (
    <AppointmentDialog
      title="Xin đổi sang ngày khác"
      description="Lịch hẹn hiện tại vẫn được giữ. Phòng khám sẽ gọi cho bạn khi có khung giờ trống trong những ngày bạn chọn."
      onClose={onClose}
    >
      <div className="grid gap-4 sm:grid-cols-2">
        <Labelled label="Từ ngày" htmlFor={`${id}-from`}>
          <Input
            id={`${id}-from`}
            type="date"
            min={clinicToday()}
            value={from}
            onChange={(event) => setFrom(event.target.value)}
          />
        </Labelled>
        <Labelled label="Đến ngày" htmlFor={`${id}-until`}>
          <Input
            id={`${id}-until`}
            type="date"
            min={from}
            value={until}
            onChange={(event) => setUntil(event.target.value)}
          />
        </Labelled>
      </div>
      <FormError error={ask.error} />
      <DialogFooter>
        <Button
          disabled={ask.isPending || !from || !until || until < from}
          onClick={() =>
            ask.mutate({
              method: "POST",
              path: "/api/slot-waitlist",
              body: {
                client_key: clientKey,
                patient_id: appointment.patient.id,
                kind: appointment.kind,
                wanted_from: from,
                wanted_until: until,
              },
            })
          }
        >
          Gửi yêu cầu
        </Button>
      </DialogFooter>
    </AppointmentDialog>
  )
}
