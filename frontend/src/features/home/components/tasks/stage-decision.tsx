import { useState } from "react"

import { useChange } from "../../api/home"
import { formatMoment } from "../../clinic-time"
import { stageLabels, timeStageLabels } from "../../labels"
import type { WaitingStage, WaitingTimeStage } from "../../types"
import { DecisionFooter, Fact, FormError, TextField } from "./parts"
import { titled } from "../../titles"

export function StageDecision({
  stage,
  onDone,
}: {
  stage: WaitingStage | WaitingTimeStage
  onDone: () => void
}) {
  const [reason, setReason] = useState("")
  const isTimeStage = "time_stage" in stage
  const decide = useChange({ success: "Đã lưu quyết định của bạn.", onDone })

  return (
    <>
      <dl className="space-y-3">
        <Fact label="Giai đoạn đề nghị">
          {isTimeStage
            ? timeStageLabels[stage.time_stage]
            : stageLabels[stage.clinical_stage]}
        </Fact>
        <Fact label="Bác sĩ khám">
          {titled(stage.proposed_by.full_name, "doctor")},{" "}
          {formatMoment(stage.proposed_at)}
        </Fact>
        {stage.reason && <Fact label="Lý do đề nghị">{stage.reason}</Fact>}
      </dl>
      <p className="text-muted-foreground">
        Khi xác nhận, hệ thống sẽ kiểm tra lại các bài tập trong lộ trình và có
        thể khóa một số bài tập.
      </p>
      <TextField
        label="Lý do"
        hint="Bắt buộc khi từ chối."
        value={reason}
        onChange={setReason}
      />
      <FormError error={decide.error} />
      <DecisionFooter
        accept="Xác nhận"
        reason={reason}
        isPending={decide.isPending}
        onDecide={(confirmed) =>
          decide.mutate({
            method: "PUT",
            path: `/api/examinations/${stage.examination_id}/${isTimeStage ? "time-stage" : "clinical-stage"}`,
            body: { confirmed, reason: reason.trim() || undefined },
          })
        }
      />
    </>
  )
}
