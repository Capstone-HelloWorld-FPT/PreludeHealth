import type { ReactNode } from "react"

import { Button } from "@/components/ui/button"
import {
  Fact,
  Group,
  dayOf,
  formatBirthDate,
  formatMoment,
  sideLabels,
  stageLabels,
  strokeTypeLabels,
  timeStageLabels,
} from "@/features/home"
import { openFile } from "@/lib/open-file"
import { cn } from "@/lib/utils"

import type { Examination } from "../api/examinations"
import {
  describeFinding,
  questionGroups,
  rareQuestions,
  retiredQuestions,
} from "../findings"
import { emergencyReason } from "./emergency-reason"

const stageStatusLabels: Record<string, string> = {
  proposed: "chờ bác sĩ chính xác nhận",
  confirmed: "đã xác nhận",
  rejected: "bị từ chối",
}

function Facts({ children }: { children: ReactNode }) {
  return (
    <dl className="grid gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-3">
      {children}
    </dl>
  )
}

export function DiagnosisSection({
  examination,
}: {
  examination: Examination
}) {
  const { onset_at, clinical_stage, clinical_stage_status } = examination
  const proposal = examination.time_stage_proposal
  return (
    <Group title="Chẩn đoán">
      {examination.is_emergency && (
        <p className="px-3 pt-3 text-sm font-medium text-destructive">
          Khẩn cấp: {emergencyReason(examination)}
        </p>
      )}
      <Facts>
        <Fact label="Chẩn đoán">{examination.diagnosis}</Fact>
        <Fact label="Có phải đột quỵ không">
          {examination.is_stroke ? "Có" : "Không"}
        </Fact>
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
              ` (${stageStatusLabels[clinical_stage_status] ?? clinical_stage_status})`}
          </Fact>
        )}
        {examination.stage_reason && (
          <Fact label="Lý do chọn giai đoạn">{examination.stage_reason}</Fact>
        )}
      </Facts>
    </Group>
  )
}

export function ScoresSection({ examination }: { examination: Examination }) {
  const scores = [
    ["NIHSS", examination.nihss],
    ["mRS", examination.mrs],
    ["Barthel", examination.barthel],
    ["FIM", examination.fim],
  ] as const
  return (
    <Group title="Thang điểm">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-3 px-3 py-4 text-sm sm:grid-cols-4">
        {scores.map(([name, score]) => (
          <Fact key={name} label={name}>
            {score ?? "Chưa chấm"}
          </Fact>
        ))}
      </dl>
    </Group>
  )
}

export function OutpatientSection({
  examination,
  mayOpenPaper,
}: {
  examination: Examination
  mayOpenPaper: boolean
}) {
  const fitness = examination.outpatient_fitness
  if (!fitness) {
    return (
      <Group title="Điều trị ngoại trú">
        <p className="px-3 py-4 text-sm text-muted-foreground">
          Chưa đánh giá trong lần khám này
        </p>
      </Group>
    )
  }
  const paper = [
    fitness.discharge_paper_issuer,
    fitness.discharge_paper_date &&
      formatBirthDate(fitness.discharge_paper_date),
  ]
    .filter(Boolean)
    .join(", ")
  const noPaper = fitness.no_discharge_paper_reason
  return (
    <Group title="Điều trị ngoại trú">
      <Facts>
        <Fact label="Quyết định">
          {fitness.is_fit ? "An toàn" : "Không an toàn"}
        </Fact>
        <Fact label="Lý do">{fitness.reason}</Fact>
        <Fact label="Bệnh kèm theo">
          {fitness.comorbidities.join("\n") || "Không có"}
        </Fact>
        <Fact label="Thuốc đang dùng">
          {fitness.current_medicines.join("\n") || "Không có"}
        </Fact>
        <Fact label="Giấy ra viện">
          {fitness.discharge_paper_issuer
            ? paper
            : `Không có${noPaper ? `: ${noPaper}` : ""}`}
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
      </Facts>
    </Group>
  )
}

export function QuestionsSection({
  examination,
}: {
  examination: Examination
}) {
  const retired = retiredQuestions.filter(({ code }) =>
    examination.findings.some((finding) => finding.factor_code === code)
  )
  const groups = [
    ...questionGroups,
    {
      title: "Câu hỏi ít gặp, chỉ cần cho một số bài tập",
      questions: [...rareQuestions, ...retired],
    },
  ].map(({ title, questions }) => ({
    title,
    answers: questions.map(({ code, label }) => ({
      code,
      label,
      lines: describeFinding(examination.findings, code).map(
        ({ place, text }) => (place ? `${place}: ${text.toLowerCase()}` : text)
      ),
    })),
  }))
  const all = groups.flatMap(({ answers }) => answers)
  const answered = all.filter(({ lines }) => lines.length > 0).length
  return (
    <Group title="Câu hỏi khám">
      <div className="px-3 py-2 text-sm text-muted-foreground">
        <p>
          {answered === 0
            ? "Lần khám này mới ghi chẩn đoán, chưa trả lời câu hỏi khám nào."
            : `Đã trả lời ${answered} trên ${all.length} câu.`}
        </p>
        {answered < all.length && (
          <p>Câu chưa trả lời làm một số bài tập bị tính là thiếu dữ liệu.</p>
        )}
      </div>
      {groups.map(({ title, answers }) => (
        <details key={title} open={answered > 0}>
          <summary className="flex min-h-11 cursor-pointer items-center rounded-lg px-3 text-sm font-medium outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
            {title}
          </summary>
          <ul
            aria-label={title}
            className="grid gap-x-6 px-3 text-sm sm:grid-cols-2"
          >
            {answers.map(({ code, label, lines }) => (
              <li
                key={code}
                className="flex flex-wrap content-start justify-between gap-x-4 border-t py-2"
              >
                <span
                  className={cn(
                    "max-w-full shrink-0",
                    lines.length === 0 && "text-muted-foreground"
                  )}
                >
                  {label}
                </span>
                {lines.length > 0 ? (
                  <span className="ml-auto text-right font-medium">
                    {lines.map((line) => (
                      <span key={line} className="block">
                        {line}
                      </span>
                    ))}
                  </span>
                ) : (
                  <span className="ml-auto text-muted-foreground">
                    Chưa trả lời
                  </span>
                )}
              </li>
            ))}
          </ul>
        </details>
      ))}
    </Group>
  )
}
