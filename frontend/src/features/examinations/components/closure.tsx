import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"

import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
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
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  RequiredNote,
  Fact,
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  TextField,
  checkFields,
  closeReasonLabels,
  errorMessage,
  formatBirthDate,
  formatMoment,
  useChange,
  titled,
} from "@/features/home"
import type { CloseReason, Closure as ClosureData } from "@/features/home"
import type { Patient } from "@/features/patients"

import { examinationQueries } from "../api/examinations"

type Episode = Patient["episodes"][number]

/** What the doctor goes through before ending a treatment as completed. */
const checklist = {
  final_assessment: "Đánh giá cuối",
  goals: "Từng mục tiêu đã đặt",
  home_exercises: "Bài tập tại nhà",
  caregiver: "Người chăm sóc",
  fast_113: "Dấu hiệu đột quỵ (FAST) và gọi 113",
  follow_up: "Lịch tái khám",
}

/** What happens after the doctor asks, for the reasons that don't end it at once. */
const waits: Partial<Record<CloseReason, string>> = {
  patient_stopped:
    "Nếu chưa có chữ ký của người bệnh, các lịch hẹn sẽ dừng ngay và trưởng khoa sẽ quyết định sau thời gian chờ.",
  lost_contact:
    "Lễ tân phải đã gọi người bệnh vào nhiều ngày khác nhau. Các lịch hẹn sẽ dừng ngay và trưởng khoa sẽ quyết định sau thời gian chờ.",
  doctor_stopped:
    "Trưởng khoa duyệt trước. Sau đó người bệnh sẽ được thông báo, rồi bạn đóng đợt điều trị tại đây.",
}

/** What stands in the way of the treatment now. */
export function TreatmentState({
  episode,
  isMain,
}: {
  episode: Episode
  isMain: boolean
}) {
  const closure = useQuery({
    ...examinationQueries.closure(episode.id),
    enabled: episode.is_closing,
  })
  const goOn = useChange({ success: "Đợt điều trị tiếp tục." })
  const open = episode.is_closing ? closure.data : null
  if (!episode.hospitalized_at && !open) return null

  return (
    <div className="mt-4">
      {episode.hospitalized_at && (
        <GroupNote isAlert>
          Đang nằm viện từ {formatMoment(episode.hospitalized_at)}. Đợt điều trị
          sẽ tiếp tục sau khi bác sĩ chính khám lại và xác nhận an toàn.
        </GroupNote>
      )}
      {open && (
        <GroupNote
          isAlert
          action={
            isMain && (
              <Button
                variant="outline"
                size="sm"
                disabled={goOn.isPending}
                onClick={() =>
                  goOn.mutate({
                    method: "DELETE",
                    path: `/api/episodes/${episode.id}/closure`,
                  })
                }
              >
                Tiếp tục điều trị
              </Button>
            )
          }
        >
          Sắp đóng đợt điều trị: {closeReasonLabels[open.reason]}.{" "}
          {nextStep(open)}
        </GroupNote>
      )}
      {goOn.isError && (
        <GroupNote isAlert>{errorMessage(goOn.error)}</GroupNote>
      )}
    </div>
  )
}

function nextStep({ status, due_on, is_due }: ClosureData) {
  const day = due_on && formatBirthDate(due_on)
  if (status === "approved") {
    return is_due
      ? "Đã hết thời gian báo trước, bác sĩ chính có thể đóng đợt điều trị."
      : `Đã duyệt. Bác sĩ chính có thể đóng từ ${day}.`
  }
  return is_due
    ? "Trưởng khoa có thể quyết định ngay."
    : `Trưởng khoa có thể quyết định từ ${day}.`
}

/** What only the main doctor does: end the treatment, or stop it for a hospital stay. */
export function EndTreatment({
  episode,
  onEnded,
}: {
  episode: Episode
  onEnded: () => Promise<void>
}) {
  const [step, setStep] = useState<"end" | "hospital" | null>(null)
  const close = () => setStep(null)
  const stay = useChange({
    success: "Đã tạm dừng đợt điều trị.",
    onDone: close,
  })

  return (
    <div className="mt-8 flex gap-1">
      {!episode.hospitalized_at && (
        <Button variant="ghost" size="sm" onClick={() => setStep("hospital")}>
          Người bệnh đang nằm viện
        </Button>
      )}
      <Button
        variant="ghost"
        size="sm"
        className="text-destructive"
        onClick={() => setStep("end")}
      >
        Đóng đợt điều trị
      </Button>
      {step === "end" && (
        <CloseDialog episodeId={episode.id} onClose={close} onEnded={onEnded} />
      )}
      <AlertDialog
        open={step === "hospital"}
        onOpenChange={(isOpen) => !isOpen && close()}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Người bệnh đang nằm viện?</AlertDialogTitle>
            <AlertDialogDescription>
              Thao tác này sẽ hủy mọi lịch hẹn còn lại. Sẽ không ai cho tập cho
              đến khi bạn khám lại.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <FormError error={stay.error} />
          <AlertDialogFooter>
            <AlertDialogCancel>Quay lại</AlertDialogCancel>
            <Button
              disabled={stay.isPending}
              onClick={() =>
                stay.mutate({
                  method: "PUT",
                  path: `/api/episodes/${episode.id}/hospital-stay`,
                })
              }
            >
              Tạm dừng điều trị
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

function CloseDialog({
  episodeId,
  onClose,
  onEnded,
}: {
  episodeId: string
  onClose: () => void
  onEnded: () => Promise<void>
}) {
  const id = useId()
  const [reason, setReason] = useState<CloseReason>("completed")
  const [summary, setSummary] = useState("")
  const [isSigned, setIsSigned] = useState(false)
  const [done, setDone] = useState<Record<string, boolean>>({})
  const [missing, setMissing] = useState<Record<string, string>>({})
  const save = useChange<{ closure: ClosureData }>({
    success: "Đã lưu.",
    onDone: ({ closure }) =>
      // After any other end the record is closed to this doctor too.
      closure.status === "closed" && closure.reason !== "condition_changed"
        ? onEnded()
        : onClose(),
  })
  const isWaiting =
    reason in waits && !(reason === "patient_stopped" && isSigned)

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Đóng đợt điều trị</DialogTitle>
          <DialogDescription>
            {isWaiting
              ? waits[reason]
              : reason === "condition_changed"
                ? "Thao tác này sẽ hủy mọi lịch hẹn còn lại và mở đợt điều trị mới với bạn."
                : "Thao tác này sẽ hủy mọi lịch hẹn còn lại. Bạn và kỹ thuật viên sẽ không mở lại được hồ sơ sau đó."}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          noValidate
          onSubmit={(event) => {
            event.preventDefault()
            if (!checkFields(event.currentTarget.elements)) return
            save.mutate({
              method: "PUT",
              path: `/api/episodes/${episodeId}/closure`,
              body: {
                reason,
                summary: summary.trim(),
                is_commitment_signed: reason === "patient_stopped" && isSigned,
                checklist:
                  reason === "completed"
                    ? Object.keys(checklist).map((item) => ({
                        item,
                        is_done: !!done[item],
                        missing_reason: done[item]
                          ? undefined
                          : (missing[item] ?? "").trim(),
                      }))
                    : undefined,
              },
            })
          }}
        >
          <Labelled label="Lý do" htmlFor={`${id}-reason`}>
            <NativeSelect
              id={`${id}-reason`}
              className="w-full"
              value={reason}
              onChange={(event) => setReason(event.target.value as CloseReason)}
            >
              {Object.entries(closeReasonLabels).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          {reason === "patient_stopped" && (
            <label className="flex cursor-pointer items-center gap-3 text-sm">
              <Checkbox checked={isSigned} onCheckedChange={setIsSigned} />
              Đã ký cam kết tự ngừng trái chỉ định
            </label>
          )}
          {reason === "completed" && (
            <fieldset className="space-y-2">
              <legend className="mb-2 text-sm font-medium">
                Danh mục kiểm
              </legend>
              {Object.entries(checklist).map(([item, label]) => (
                <div key={item} className="space-y-1">
                  <label className="flex cursor-pointer items-center gap-3 text-sm">
                    <Checkbox
                      checked={!!done[item]}
                      onCheckedChange={(isDone) =>
                        setDone((old) => ({ ...old, [item]: isDone }))
                      }
                    />
                    {label}
                  </label>
                  {!done[item] && (
                    <TextField
                      label={`Vì sao chưa làm: ${label}`}
                      required
                      error="Hãy ghi lý do, hoặc đánh dấu đã làm."
                      value={missing[item] ?? ""}
                      onChange={(value) =>
                        setMissing((old) => ({ ...old, [item]: value }))
                      }
                    />
                  )}
                </div>
              ))}
            </fieldset>
          )}
          <TextField
            label="Tổng kết"
            hint="Kết quả đã đạt được và bước tiếp theo."
            required
            error="Hãy nhập tổng kết."
            value={summary}
            onChange={setSummary}
          />
          <FormError error={save.error} />
          <RequiredNote />
          <DialogFooter>
            <Button
              type="submit"
              variant="destructive"
              disabled={save.isPending}
            >
              {isWaiting ? "Đề nghị đóng" : "Đóng đợt điều trị"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

/** How an earlier treatment ended. */
export function Closure({ episodeId }: { episodeId: string }) {
  const closure = useQuery(examinationQueries.closure(episodeId))
  return (
    <Group title="Đợt điều trị đã đóng">
      <Loaded query={closure}>
        {(ended) =>
          ended && (
            <dl className="grid gap-x-6 gap-y-3 px-3 py-2 text-sm sm:grid-cols-3">
              <Fact label="Ngày đóng">
                {ended.closed_at && formatMoment(ended.closed_at)}
              </Fact>
              <Fact label="Lý do">{closeReasonLabels[ended.reason]}</Fact>
              <Fact label="Người thực hiện">
                {titled(ended.requested_by.full_name, "doctor")}
              </Fact>
              <div className="sm:col-span-3">
                <Fact label="Tổng kết">{ended.summary}</Fact>
              </div>
            </dl>
          )
        }
      </Loaded>
    </Group>
  )
}
