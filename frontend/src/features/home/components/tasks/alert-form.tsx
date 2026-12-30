import { useState } from "react"
import { Link } from "@tanstack/react-router"

import { CallEmergency } from "@/components/call-emergency"
import { Button } from "@/components/ui/button"
import { Checkbox } from "@/components/ui/checkbox"
import { DialogFooter } from "@/components/ui/dialog"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { symptomLabels } from "../../labels"
import type { UnwellAlert } from "../../types"
import { Fact, FormError, TextField } from "./parts"

export function AlertForm({
  alert,
  onDone,
}: {
  alert: UnwellAlert
  onDone: () => void
}) {
  const [outcome, setOutcome] = useState("")
  const [isFalseAlarm, setIsFalseAlarm] = useState(false)
  const close = useChange({
    success: "Đã lưu. Người bệnh có thể tập lại.",
    onDone,
  })
  const isUrgent = alert.level === "urgent"

  return (
    <>
      {isUrgent && <CallEmergency />}
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Triệu chứng">
          {alert.symptoms.map((it) => symptomLabels[it]).join("\n")}
        </Fact>
        <Fact label="Người báo">
          {alert.reported_by.full_name}, {formatMoment(alert.reported_at)}
        </Fact>
        <Fact label="Số điện thoại">
          {alert.phone ? (
            <a className="hover:underline" href={`tel:${alert.phone}`}>
              {alert.phone}
            </a>
          ) : (
            "Không có"
          )}
        </Fact>
        {alert.note && <Fact label="Ghi chú">{alert.note}</Fact>}
        {alert.source === "chatbot" && <Fact label="Nguồn">Từ hỏi đáp AI</Fact>}
      </dl>
      {alert.may_close ? (
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            close.mutate({
              method: "PUT",
              path: `/api/alerts/${alert.id}/closure`,
              body: { outcome: outcome.trim(), is_false_alarm: isFalseAlarm },
            })
          }}
        >
          <TextField
            label="Kết quả kiểm tra và xử trí"
            hint={
              isUrgent
                ? "Với cảnh báo khẩn cấp, cần khám lại người bệnh trước khi đóng."
                : undefined
            }
            value={outcome}
            onChange={setOutcome}
          />
          <label className="flex cursor-pointer items-center gap-3 text-sm">
            <Checkbox
              checked={isFalseAlarm}
              onCheckedChange={setIsFalseAlarm}
            />
            Báo nhầm
          </label>
          <FormError error={close.error} />
          <DialogFooter>
            <Button
              variant="outline"
              nativeButton={false}
              render={
                <Link
                  to="/patients/$patientId"
                  params={{ patientId: alert.patient.id }}
                />
              }
            >
              Mở hồ sơ người bệnh
            </Button>
            <Button type="submit" disabled={close.isPending || !outcome.trim()}>
              Cho phép tập lại
            </Button>
          </DialogFooter>
        </form>
      ) : (
        <p className="text-muted-foreground">
          Bài tập đang tạm dừng cho đến khi bác sĩ chính đóng cảnh báo này.
        </p>
      )}
    </>
  )
}
