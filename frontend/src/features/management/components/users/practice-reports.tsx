import { useId, useState } from "react"
import { useMutation, useQuery } from "@tanstack/react-query"
import { DownloadIcon } from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import {
  clinicToday,
  FormError,
  formatBirthDate,
  Labelled,
  timeLeft,
} from "@/features/home"
import { cn } from "@/lib/utils"

import {
  downloadPractice,
  managementQueries,
  sendPracticeReport,
} from "../../api/management"
import type { PracticeReport } from "../../api/management"
import { useManagementMutation } from "../../hooks/use-management-mutation"
import { errorMessage } from "../shared/format"

const kindLabels: Record<PracticeReport["kind"], string> = {
  joined: "Thêm người hành nghề",
  changed: "Đổi đăng ký hành nghề",
  left: "Ngừng hành nghề tại phòng khám",
}

/** What the health authority still has to be told, and the list to send. Only whoever manages roles sees it. */
export function PracticeReports() {
  const { data } = useQuery(managementQueries.practiceReports())
  const download = useMutation({
    mutationFn: downloadPractice,
    onError: (error) => toast.error(errorMessage(error)),
  })
  if (!data) return null

  return (
    <section
      aria-label="Báo Sở Y tế"
      className="mb-4 space-y-3 rounded-2xl border p-4 text-sm"
    >
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">
          {data.length > 0
            ? `Cần báo Sở Y tế (${data.length})`
            : "Không có thay đổi nhân sự nào cần báo Sở Y tế"}
        </h2>
        <Button
          size="sm"
          variant="outline"
          disabled={download.isPending}
          onClick={() => download.mutate()}
        >
          <DownloadIcon aria-hidden />
          Tải danh sách hành nghề
        </Button>
      </div>
      {data.length > 0 && (
        <ul className="divide-y rounded-xl border">
          {data.map((report) => (
            <ReportRow key={report.id} report={report} />
          ))}
        </ul>
      )}
    </section>
  )
}

function ReportRow({ report }: { report: PracticeReport }) {
  const id = useId()
  const [day, setDay] = useState(clinicToday())
  const send = useManagementMutation({
    mutationFn: () => sendPracticeReport(report.id, day),
    success: "Đã ghi ngày báo Sở Y tế",
  })
  const isLate = report.due_on !== null && report.due_on < clinicToday()

  return (
    <li className="space-y-2 p-3">
      <form
        aria-label={`${report.staff.full_name}: ${kindLabels[report.kind]}`}
        className="flex flex-wrap items-end justify-between gap-3"
        onSubmit={(event) => {
          event.preventDefault()
          send.mutate(undefined)
        }}
      >
        <div>
          <p className="font-medium">{report.staff.full_name}</p>
          <p className="text-muted-foreground">{kindLabels[report.kind]}</p>
          <p
            className={cn(
              "text-xs text-muted-foreground",
              isLate && "text-destructive"
            )}
          >
            {report.due_on
              ? `Hạn ${formatBirthDate(report.due_on)}, ${timeLeft(report.due_on)}`
              : "Phòng khám chưa đặt hạn báo khi chỉ đổi giờ làm"}
          </p>
        </div>
        <div className="flex items-end gap-2">
          <Labelled label="Ngày đã báo" htmlFor={id}>
            <Input
              id={id}
              type="date"
              required
              max={clinicToday()}
              value={day}
              onChange={(event) => setDay(event.target.value)}
            />
          </Labelled>
          <Button type="submit" size="sm" disabled={send.isPending}>
            Đã báo
          </Button>
        </div>
      </form>
      <FormError error={send.error} />
    </li>
  )
}
