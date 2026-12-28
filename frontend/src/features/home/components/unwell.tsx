import { useState } from "react"
import { HeartPulseIcon, PhoneIcon } from "lucide-react"

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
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

import { useChange } from "../api/home"
import { symptomLabels, urgentSymptoms } from "../labels"
import type { Symptom, UnwellAlert } from "../types"
import { FormError, TextField } from "./tasks/parts"

/** Reports that the patient feels unwell, which stops their exercises. */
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

/** The application never calls anybody itself. */
export function CallEmergency() {
  return (
    <Alert variant="destructive">
      <PhoneIcon aria-hidden />
      <AlertTitle>
        <a href="tel:113" className="underline">
          Gọi 113 ngay
        </a>
      </AlertTitle>
      <AlertDescription>
        Đây có thể là tình huống khẩn cấp. Bạn cũng có thể gọi 115. Đừng chờ
        phòng khám trả lời.
      </AlertDescription>
    </Alert>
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
  const isUrgent = symptoms.some((it) => urgentSymptoms.includes(it))

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">
            {sent ? "Phòng khám đã nhận thông tin" : "Bạn thấy thế nào?"}
          </DialogTitle>
          <DialogDescription>
            {sent
              ? "Tạm ngừng tập cho đến khi bác sĩ chính xác nhận bạn có thể tập lại an toàn."
              : "Dừng tập ngay và chọn tất cả dấu hiệu bạn đang gặp."}
          </DialogDescription>
        </DialogHeader>
        {(isUrgent || sent?.level === "urgent") && <CallEmergency />}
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
