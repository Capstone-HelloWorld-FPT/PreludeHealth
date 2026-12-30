import { TriangleAlertIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import {
  Fact,
  dayOf,
  formatBirthDate,
  formatMoment,
  sideLabels,
  stageLabels,
  strokeTypeLabels,
  timeStageLabels,
  titled,
} from "@/features/home"
import { openFile } from "@/lib/open-file"

import type { Examination } from "../api/examinations"
import { allQuestions, describeFinding, retiredQuestions } from "../findings"

const stageStatusLabels: Record<string, string> = {
  proposed: "chờ bác sĩ chính xác nhận",
  confirmed: "đã xác nhận",
  rejected: "bị từ chối",
}

export function ExaminationDetails({
  examination,
  isLatest,
  mayOpenPaper,
}: {
  examination: Examination
  isLatest: boolean
  mayOpenPaper: boolean
}) {
  const {
    onset_at,
    clinical_stage,
    clinical_stage_status,
    outpatient_fitness: fitness,
  } = examination
  const scores = [
    ["NIHSS", examination.nihss],
    ["mRS", examination.mrs],
    ["Barthel", examination.barthel],
    ["FIM", examination.fim],
  ].filter(([, score]) => score !== null)
  const hasAnswer = (code: string) =>
    examination.findings.some((finding) => finding.factor_code === code)
  const questions = [
    ...allQuestions,
    ...retiredQuestions.filter(({ code }) => hasAnswer(code)),
  ]
  const answers = questions.map(({ code, label }) => ({
    code,
    label,
    text: describeFinding(examination.findings, code),
  }))
  const unknown = answers.filter(({ text }) => text === null)
  const proposal = examination.time_stage_proposal

  return (
    <details open={isLatest}>
      <summary className="flex min-h-11 cursor-pointer flex-wrap items-center gap-x-2 rounded-lg px-3 py-1.5 text-sm outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        {examination.is_emergency && (
          <TriangleAlertIcon
            role="img"
            aria-label="Khẩn cấp"
            className="size-4 text-destructive"
          />
        )}
        <span className="font-medium">
          {formatMoment(examination.recorded_at)}
        </span>
        <span className="text-muted-foreground">
          {titled(examination.recorded_by.full_name, "doctor")}
        </span>
      </summary>
      <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
        <Fact label="Chẩn đoán">
          {examination.diagnosis}
          {!examination.is_stroke && " (không phải đột quỵ)"}
        </Fact>
        {examination.is_emergency && (
          <Fact label="Khẩn cấp">
            <span className="font-medium text-destructive">
              {examination.is_new_stroke_suspected
                ? "Nghi đột quỵ mới"
                : examination.is_time_stage_uncertain
                  ? "Đột quỵ có thể dưới 24 giờ"
                  : "Đột quỵ dưới 24 giờ"}
            </span>
          </Fact>
        )}
        {examination.stroke_type && (
          <Fact label="Loại đột quỵ">
            {strokeTypeLabels[examination.stroke_type]}
          </Fact>
        )}
        {examination.affected_side && (
          <Fact label="Bên bị ảnh hưởng">
            {sideLabels[examination.affected_side]}
          </Fact>
        )}
        {onset_at && (
          <Fact label="Thời điểm khởi phát">
            {examination.onset_hour_unknown
              ? `${formatBirthDate(dayOf(onset_at))}, không rõ giờ`
              : formatMoment(onset_at)}
            {examination.onset_estimated && " (ước tính)"}
          </Fact>
        )}
        {examination.time_stage && (
          <Fact label="Thời gian từ khởi phát">
            {timeStageLabels[examination.time_stage]}
            {examination.is_time_stage_uncertain && " (chưa chắc)"}
            {examination.time_stage_source === "override" &&
              " (bác sĩ tự chọn)"}
          </Fact>
        )}
        {examination.time_stage_reason && (
          <Fact label="Lý do bác sĩ tự chọn">
            {examination.time_stage_reason}
          </Fact>
        )}
        {proposal && proposal.status !== "confirmed" && (
          <Fact label="Đề nghị đổi giai đoạn theo thời gian">
            {timeStageLabels[proposal.time_stage]} (
            {stageStatusLabels[proposal.status]})
            {proposal.reason && `: ${proposal.reason}`}
          </Fact>
        )}
        {clinical_stage && (
          <Fact label="Giai đoạn lâm sàng">
            {stageLabels[clinical_stage]}
            {clinical_stage_status &&
              clinical_stage_status !== "confirmed" &&
              ` (${stageStatusLabels[clinical_stage_status] ?? clinical_stage_status})`}
          </Fact>
        )}
        {examination.stage_reason && (
          <Fact label="Lý do chọn giai đoạn">{examination.stage_reason}</Fact>
        )}
        {scores.length > 0 && (
          <Fact label="Thang điểm">
            {scores.map(([name, score]) => `${name} ${score}`).join(" · ")}
          </Fact>
        )}
        <Fact label="Điều trị ngoại trú">
          {fitness
            ? `${fitness.is_fit ? "An toàn" : "Không an toàn"}: ${fitness.reason}`
            : "Lần khám này không ghi"}
        </Fact>
        {fitness && fitness.comorbidities.length > 0 && (
          <Fact label="Bệnh kèm theo">{fitness.comorbidities.join("\n")}</Fact>
        )}
        {fitness && fitness.current_medicines.length > 0 && (
          <Fact label="Thuốc đang dùng">
            {fitness.current_medicines.join("\n")}
          </Fact>
        )}
        {fitness && (
          <Fact label="Giấy ra viện">
            {fitness.discharge_paper_issuer
              ? [
                  fitness.discharge_paper_issuer,
                  fitness.discharge_paper_date &&
                    formatBirthDate(fitness.discharge_paper_date),
                ]
                  .filter(Boolean)
                  .join(", ")
              : `Không có${fitness.no_discharge_paper_reason ? `: ${fitness.no_discharge_paper_reason}` : ""}`}
            {mayOpenPaper && fitness.discharge_paper_file_id && (
              <Button
                variant="link"
                size="sm"
                className="block h-auto p-0"
                onClick={() =>
                  void openFile(
                    `/api/examinations/${examination.id}/discharge-paper`
                  )
                }
              >
                Xem giấy ra viện
              </Button>
            )}
          </Fact>
        )}
      </dl>
      <ul className="grid gap-x-6 px-3 pb-2 text-sm sm:grid-cols-2">
        {answers.map(
          ({ code, label, text }) =>
            text && (
              <li
                key={code}
                className="flex justify-between gap-4 border-t py-2"
              >
                {label}
                <span className="text-right font-medium">{text}</span>
              </li>
            )
        )}
      </ul>
      {unknown.length > 0 && (
        <p className="border-t px-3 py-2 text-sm text-muted-foreground">
          Chưa rõ: {unknown.map(({ label }) => label).join("; ")}
        </p>
      )}
    </details>
  )
}
