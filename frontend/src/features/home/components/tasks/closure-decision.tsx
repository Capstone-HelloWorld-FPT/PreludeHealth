import { useState } from "react"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { closeReasonLabels } from "../../labels"
import type { Closure } from "../../types"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"
import { titled } from "../../titles"

/** The second side of a treatment that ends early. */
export function ClosureDecision({
  closure,
  onDone,
}: {
  closure: Closure
  onDone: () => void
}) {
  const [note, setNote] = useState("")
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })

  return (
    <>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Fact label="Lý do">{closeReasonLabels[closure.reason]}</Fact>
        <Fact label="Người đề nghị">
          {titled(closure.requested_by.full_name, "doctor")},{" "}
          {formatMoment(closure.requested_at)}
        </Fact>
        <div className="sm:col-span-2">
          <Fact label="Tóm tắt">{closure.summary}</Fact>
        </div>
      </dl>
      <TextField
        label="Ghi chú"
        hint="Lý do hoặc bước tiếp theo của phòng khám. Bắt buộc với cả hai lựa chọn."
        value={note}
        onChange={setNote}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Đóng đợt điều trị"
        reject="Tiếp tục điều trị"
        reason={note}
        cannotAccept={!note.trim()}
        isPending={decide.isPending}
        onDecide={(isApproved) =>
          decide.mutate({
            method: "PUT",
            path: `/api/episodes/${closure.episode_id}/closure/decision`,
            body: { is_approved: isApproved, note: note.trim() },
          })
        }
      />
    </>
  )
}
