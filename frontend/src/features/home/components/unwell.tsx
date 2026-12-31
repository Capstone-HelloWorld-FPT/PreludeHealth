import { useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { HeartPulseIcon } from "lucide-react"

import { CallEmergency } from "@/components/call-emergency"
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

import { homeQueries, useChange } from "../api/home"
import { symptomLabels, urgentSymptoms } from "../labels"
import type { Symptom, UnwellAlert } from "../types"
import { FormError, TextField } from "./tasks/parts"

/** Reports that the patient feels unwell, which stops their exercises unless the clinic only records such a sign. */
export function ReportButton({ episodeId }: { episodeId: string }) {
  const [isOpen, setIsOpen] = useState(false)
  return (
    <>
      <Button variant="destructive" size="sm" onClick={() => setIsOpen(true)}>
        <HeartPulseIcon aria-hidden />
        Thấy không ổn
      </Button>
      {isOpen && (
        <ReportDialog episodeId={episodeId} onClose={() => setIsOpen(false)} />
      )}
    </>
  )
}

function ReportDialog({
  episodeId,
  onClose,
}: {
  episodeId: string
  onClose: () => void
}) {
  const [clientKey] = useState(() => crypto.randomUUID())
  const [symptoms, setSymptoms] = useState<Array<Symptom>>([])
  const [note, setNote] = useState("")
  const [sent, setSent] = useState<UnwellAlert | null>(null)
  const send = useChange<{ alert: UnwellAlert }>({
    onDone: ({ alert }) => setSent(alert),
  })
  const isUrgent =
    sent?.level === "urgent" ||
    symptoms.some((it) => urgentSymptoms.includes(it))

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            {sent ? "Phòng khám đã nhận thông tin" : "Bạn thấy thế nào?"}
          </DialogTitle>
          <DialogDescription>
            {sent
              ? sent.level === "note"
                ? "Dấu hiệu này đã được ghi vào hồ sơ. Nếu thấy nặng hơn hoặc có dấu hiệu khác, hãy dừng tập và báo lại."
                : "Tạm ngừng tập cho đến khi bác sĩ chính xác nhận bạn có thể tập lại an toàn."
              : "Dừng tập ngay và chọn tất cả dấu hiệu bạn đang gặp."}
          </DialogDescription>
        </DialogHeader>
        {isUrgent && <CallEmergency />}
        <WhomToCall isUrgent={isUrgent} />
        {sent ? (
          <DialogFooter>
            <Button onClick={onClose}>Đóng</Button>
          </DialogFooter>
        ) : (
          <form
            className="space-y-4"
            onSubmit={(event) => {
              event.preventDefault()
              send.mutate({
                method: "POST",
                path: `/api/episodes/${episodeId}/alerts`,
                body: {
                  client_key: clientKey,
                  symptoms,
                  note: note.trim() || undefined,
                },
              })
            }}
          >
            <ul>
              {(Object.keys(symptomLabels) as Array<Symptom>).map((symptom) => (
                <li key={symptom}>
                  <label className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-2 hover:bg-muted/50">
                    <Checkbox
                      checked={symptoms.includes(symptom)}
                      onCheckedChange={(isChecked) =>
                        setSymptoms(
                          isChecked
                            ? [...symptoms, symptom]
                            : symptoms.filter((it) => it !== symptom)
                        )
                      }
                    />
                    {symptomLabels[symptom]}
                  </label>
                </li>
              ))}
            </ul>
            <TextField
              label="Ghi chú thêm (không bắt buộc)"
              value={note}
              onChange={setNote}
            />
            <FormError error={send.error} />
            <DialogFooter>
              <Button
                type="submit"
                variant="destructive"
                disabled={send.isPending || symptoms.length === 0}
              >
                Báo phòng khám
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}

/** Shows nothing while the clinic's details are missing: reporting never waits for them. */
function WhomToCall({ isUrgent }: { isUrgent: boolean }) {
  const { data: clinic } = useQuery(homeQueries.clinic())
  if (!clinic) return null
  const call = (phone: string) => (
    <a href={`tel:${phone}`} className="font-medium underline">
      {phone}
    </a>
  )
  return (
    <div className="space-y-1 px-2 text-sm">
      <p>Điện thoại trực của phòng khám: {call(clinic.duty_phone)}</p>
      {isUrgent && clinic.nearby_hospitals.length > 0 && (
        <>
          <p>Bệnh viện gần:</p>
          <ul className="list-disc pl-5">
            {clinic.nearby_hospitals.map((it) => (
              <li key={`${it.name} ${it.phone}`}>
                {it.name}, {call(it.phone)}
                {it.address && ` (${it.address})`}
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}
