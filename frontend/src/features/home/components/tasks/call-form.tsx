import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"

import { homeQueries, useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { callLabels } from "../../labels"
import type { CallTask } from "../../types"
import { Labelled } from "../labelled"
import { FormError, TextField } from "./parts"

const outcomes = {
  reached: "Đã nói chuyện",
  no_answer: "Không nghe máy",
  wrong_number: "Sai số",
  wants_to_stop: "Muốn dừng điều trị",
  in_hospital: "Đang nằm viện",
}
type Outcome = keyof typeof outcomes

export function CallForm({
  call,
  onDone,
}: {
  call: CallTask
  onDone: () => void
}) {
  const id = useId()
  const [outcome, setOutcome] = useState<Outcome>("reached")
  const [result, setResult] = useState("")
  const { data: visit } = useQuery({
    ...homeQueries.visit(call.visit_id ?? ""),
    enabled: call.visit_id !== null,
  })
  const save = useChange({ success: "Đã ghi nhận cuộc gọi.", onDone })
  const choose = (choice: "keep_day" | "reschedule") =>
    save.mutate({
      method: "PUT",
      path: `/api/visits/${call.visit_id}/patient-choice`,
      body: { choice },
    })

  return (
    <>
      <div className="space-y-1">
        <p>{callLabels[call.kind]}</p>
        {visit?.starts_at && (
          <p className="text-muted-foreground">
            Lịch khám lúc {formatMoment(visit.starts_at)} với{" "}
            {(visit.covering_doctor ?? visit.doctor).full_name}
          </p>
        )}
      </div>
      {call.kind === "choose_day" && call.visit_id && (
        <div className="flex flex-wrap gap-2">
          <Button disabled={save.isPending} onClick={() => choose("keep_day")}>
            Giữ ngày khám
          </Button>
          <Button
            variant="outline"
            disabled={save.isPending}
            onClick={() => choose("reschedule")}
          >
            Đổi ngày khác
          </Button>
        </div>
      )}
      <Labelled
        label={
          call.kind === "choose_day"
            ? "Hoặc đóng cuộc gọi khi chưa có câu trả lời"
            : "Kết quả cuộc gọi"
        }
        htmlFor={`${id}-outcome`}
      >
        <NativeSelect
          id={`${id}-outcome`}
          className="w-full"
          value={outcome}
          onChange={(event) => setOutcome(event.target.value as Outcome)}
        >
          {Object.entries(outcomes).map(([value, label]) => (
            <NativeSelectOption key={value} value={value}>
              {label}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </Labelled>
      <TextField
        label="Ghi chú"
        hint={
          outcome === "no_answer" || outcome === "wrong_number"
            ? "Cuộc gọi vẫn ở danh sách để thử gọi lại."
            : undefined
        }
        value={result}
        onChange={setResult}
      />
      <FormError error={save.error} />
      <DialogFooter>
        <Button
          disabled={save.isPending || !result.trim()}
          onClick={() =>
            save.mutate({
              method: "PUT",
              path: `/api/call-tasks/${call.id}/result`,
              body: { outcome, result: result.trim() },
            })
          }
        >
          Lưu cuộc gọi
        </Button>
      </DialogFooter>
    </>
  )
}
