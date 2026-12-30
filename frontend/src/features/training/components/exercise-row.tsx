import { LockIcon, TriangleAlertIcon } from "lucide-react"

import { ExpiredSource } from "@/components/expired-source"
import { Fact } from "@/features/home"

import type { RoadmapItem } from "../api/training"

const days = ["T2", "T3", "T4", "T5", "T6", "T7", "CN"]

/** One exercise on a line. It opens to everything the doctor wrote. */
export function ExerciseRow({ item }: { item: RoadmapItem }) {
  return (
    <details className="text-sm">
      <summary className="flex min-h-11 cursor-pointer items-center gap-3 rounded-lg px-3 py-1.5 outline-none hover:bg-muted/50 focus-visible:ring-3 focus-visible:ring-ring/50">
        <span className="min-w-0 flex-1 sm:flex sm:items-baseline sm:gap-3">
          <span className="block font-medium sm:shrink-0">{item.name}</span>
          <span className="block truncate text-muted-foreground">
            {item.dose ?? "Chưa ghi liều lượng"}
          </span>
        </span>
        {item.group === "caution" && (
          <TriangleAlertIcon
            role="img"
            aria-label="Thận trọng"
            className="size-4 shrink-0 text-destructive"
          />
        )}
        {item.is_locked && (
          <LockIcon
            role="img"
            aria-label="Đã khóa"
            className="size-4 shrink-0 text-destructive"
          />
        )}
        {item.is_home && (
          <span className="shrink-0 text-muted-foreground">
            Tập thêm tại nhà
          </span>
        )}
      </summary>
      <dl className="grid gap-x-6 gap-y-3 px-3 pt-1 pb-4 sm:grid-cols-3">
        {item.is_locked && (
          <Fact label="Đã khóa">Tạm thời không tập bài này.</Fact>
        )}
        {item.frequency && <Fact label="Tần suất">{item.frequency}</Fact>}
        {item.stop_signs && <Fact label="Dừng khi">{item.stop_signs}</Fact>}
        {item.safety_note && <Fact label="An toàn">{item.safety_note}</Fact>}
        {item.is_home && (
          <Fact label="Tại nhà">
            {[
              item.home_days.length === 7
                ? "Mỗi ngày"
                : item.home_days.map((day) => days[day - 1]).join(", "),
              item.home_times_per_day && `${item.home_times_per_day} lần/ngày`,
            ]
              .filter(Boolean)
              .join(" · ")}
          </Fact>
        )}
        {item.home_support && (
          <Fact label="Người hỗ trợ tại nhà">{item.home_support}</Fact>
        )}
        {item.home_stop_when && (
          <Fact label="Dừng tập tại nhà khi">{item.home_stop_when}</Fact>
        )}
        {item.is_doctor_added && (
          <Fact label="Nguồn">Bác sĩ tự thêm, không kèm tài liệu</Fact>
        )}
        {item.is_self_checked && (
          <Fact label="Chống chỉ định">Bác sĩ đã tự kiểm</Fact>
        )}
        {item.citations.map((source) => (
          <Fact
            key={source.passage_id}
            label={`${source.document_number}${source.page ? `, trang ${source.page}` : ""}`}
          >
            {source.heading}
            {!source.is_in_force && <ExpiredSource />}
          </Fact>
        ))}
      </dl>
    </details>
  )
}
