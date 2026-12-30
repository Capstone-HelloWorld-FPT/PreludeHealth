import { Link } from "@tanstack/react-router"
import { TriangleAlertIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { formatMoment, timeStageLabels, titled } from "@/features/home"

import type { Examination } from "../api/examinations"
import { emergencyReason } from "./emergency-reason"

export function ExaminationRow({
  patientId,
  examination,
}: {
  patientId: string
  examination: Examination
}) {
  const at = formatMoment(examination.recorded_at)
  const fitness = examination.outpatient_fitness
  const facts = [
    examination.time_stage && timeStageLabels[examination.time_stage],
    examination.barthel !== null && `Barthel ${examination.barthel}`,
    fitness?.is_fit === true && "Đủ điều kiện ngoại trú",
    fitness?.is_fit === false && "Chưa đủ điều kiện ngoại trú",
  ]
    .filter(Boolean)
    .join(" · ")
  return (
    <li className="relative flex flex-col gap-2 rounded-lg px-3 py-3 text-sm hover:bg-muted/50 sm:flex-row sm:items-start">
      <div className="min-w-0 flex-1 space-y-1">
        <p className="font-medium">
          {examination.is_unseen && (
            <>
              <span
                aria-hidden
                className="mr-2 inline-block size-2 rounded-full bg-cite align-middle"
              />
              <span className="sr-only">Chưa xem: </span>
            </>
          )}
          {at} · {titled(examination.recorded_by.full_name, "doctor")}
        </p>
        <p>{examination.diagnosis}</p>
        {facts && <p className="text-muted-foreground">{facts}</p>}
        {examination.is_emergency && (
          <p className="flex items-center gap-1 font-medium text-destructive">
            <TriangleAlertIcon aria-hidden className="size-4" />
            Khẩn cấp: {emergencyReason(examination)}
          </p>
        )}
      </div>
      <Button
        variant="outline"
        size="sm"
        className="h-9 self-start after:absolute after:inset-0 after:rounded-lg active:not-aria-[haspopup]:translate-none sm:h-7"
        aria-label={`Xem chi tiết lần khám lúc ${at}`}
        nativeButton={false}
        render={
          <Link
            to="/patients/$patientId/examinations/$examinationId"
            params={{ patientId, examinationId: examination.id }}
          />
        }
      >
        Xem chi tiết
      </Button>
    </li>
  )
}
