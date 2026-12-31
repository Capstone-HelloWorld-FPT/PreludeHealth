import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"
import { toast } from "sonner"

import { EmptyState } from "@/components/empty-state"
import {
  AlertDialog,
  AlertDialogAction,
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
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  RequiredNote,
  clinicToday,
  formatBirthDate as formatDate,
  formatDay,
  useChange,
} from "@/features/home"
import { calendarQuery } from "@/features/shifts"
import type { ClinicClosure, Half, OpeningHours } from "@/features/shifts"

const halfLabels: Record<ClinicClosure["half"], string> = {
  whole: "Cả ngày",
  morning: "Buổi sáng",
  afternoon: "Buổi chiều",
}

const kindLabels: Record<ClinicClosure["kind"], string> = {
  legal: "Ngày lễ theo luật",
  clinic: "Phòng khám tự nghỉ",
}

/** The week starts on Monday; the API counts from Sunday. */
const weekdays = [
  [1, "Thứ Hai"],
  [2, "Thứ Ba"],
  [3, "Thứ Tư"],
  [4, "Thứ Năm"],
  [5, "Thứ Sáu"],
  [6, "Thứ Bảy"],
  [0, "Chủ nhật"],
] as const

/** When the clinic is open each week, and the days off from today to the end of next year. */
export function ClinicCalendar() {
  const today = clinicToday()
  const calendar = useQuery(
    calendarQuery(today, `${Number(today.slice(0, 4)) + 1}-12-31`)
  )
  const [open, setOpen] = useState<"hours" | "closure" | null>(null)
  const [removing, setRemoving] = useState<ClinicClosure | null>(null)

  return (
    <>
      <Group
        title="Giờ mở cửa"
        actions={
          calendar.data && (
            <Button size="sm" variant="ghost" onClick={() => setOpen("hours")}>
              Sửa giờ mở cửa
            </Button>
          )
        }
      >
        <Loaded query={calendar}>
          {({ opening_hours: hours }) =>
            hours.length === 0 ? (
              <GroupNote>
                Chưa nhập giờ mở cửa. Các hạn của phòng khám tạm bỏ qua thứ Bảy
                và Chủ nhật, hạn theo luật chưa bỏ qua ngày nghỉ hằng tuần.
              </GroupNote>
            ) : (
              <dl className="divide-y text-sm">
                {weekdays.map(([weekday, name]) => (
                  <div
                    key={weekday}
                    className="flex justify-between gap-4 px-3 py-2"
                  >
                    <dt>{name}</dt>
                    <dd className="text-right text-muted-foreground tabular-nums">
                      {hours
                        .filter((it) => it.weekday === weekday)
                        .map((it) => `${it.opens_at} – ${it.closes_at}`)
                        .join(", ") || "Nghỉ"}
                    </dd>
                  </div>
                ))}
              </dl>
            )
          }
        </Loaded>
      </Group>
      <Group
        title="Ngày nghỉ sắp tới"
        actions={
          <Button size="sm" variant="ghost" onClick={() => setOpen("closure")}>
            <PlusIcon aria-hidden />
            Thêm ngày nghỉ
          </Button>
        }
      >
        <Loaded query={calendar}>
          {({ closures }) =>
            closures.length === 0 ? (
              <EmptyState title="Chưa có ngày nghỉ nào sắp tới" />
            ) : (
              <ul className="divide-y">
                {closures.map((closure) => (
                  <li
                    key={closure.id}
                    className="flex flex-wrap items-center gap-x-4 gap-y-1 px-3 py-2.5 text-sm"
                  >
                    <div className="min-w-0 flex-1 basis-60">
                      <p className="font-medium">{closure.name}</p>
                      <p className="text-muted-foreground">
                        {formatDay(closure.day)}, {closure.day.slice(0, 4)} ·{" "}
                        {halfLabels[closure.half]} · {kindLabels[closure.kind]}
                      </p>
                    </div>
                    <Button
                      size="sm"
                      variant="outline"
                      aria-label={`Xóa ngày nghỉ ${formatDate(closure.day)}`}
                      onClick={() => setRemoving(closure)}
                    >
                      Xóa
                    </Button>
                  </li>
                ))}
              </ul>
            )
          }
        </Loaded>
      </Group>
      {open === "hours" && calendar.data && (
        <HoursDialog
          saved={calendar.data.opening_hours}
          onClose={() => setOpen(null)}
        />
      )}
      {open === "closure" && <ClosureDialog onClose={() => setOpen(null)} />}
      {removing && (
        <RemoveDialog closure={removing} onClose={() => setRemoving(null)} />
      )}
    </>
  )
}

const halves = [
  { half: "morning", min: undefined, max: "12:00" },
  { half: "afternoon", min: "12:00", max: undefined },
] as const

const usualWeek: Array<OpeningHours> = [1, 2, 3, 4, 5].flatMap((weekday) => [
  { weekday, half: "morning", opens_at: "07:30", closes_at: "11:30" },
  { weekday, half: "afternoon", opens_at: "13:30", closes_at: "17:00" },
])

/** One set of hours for every weekday that is ticked. */
function HoursDialog({
  saved,
  onClose,
}: {
  saved: Array<OpeningHours>
  onClose: () => void
}) {
  const id = useId()
  const week = saved.length > 0 ? saved : usualWeek
  const [open, setOpen] = useState(() => week.map((it) => it.weekday))
  const [times, setTimes] = useState(() => {
    const timesOf = (half: Half) => {
      const it = week.find((row) => row.half === half)
      return { opens_at: it?.opens_at ?? "", closes_at: it?.closes_at ?? "" }
    }
    return { morning: timesOf("morning"), afternoon: timesOf("afternoon") }
  })
  const save = useChange({ success: "Đã lưu giờ mở cửa.", onDone: onClose })
  const hours = weekdays
    .filter(([weekday]) => open.includes(weekday))
    .flatMap(([weekday]) =>
      halves
        .filter(({ half }) => times[half].opens_at || times[half].closes_at)
        .map(({ half }) => ({ weekday, half, ...times[half] }))
    )

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Giờ mở cửa hằng tuần</DialogTitle>
          <DialogDescription>
            Khung giờ này áp dụng cho mọi ngày được chọn. Ca làm việc đã xếp giữ
            nguyên, chỉ ca xếp sau này phải nằm trong giờ mới.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            save.mutate({
              method: "PUT",
              path: "/api/opening-hours",
              body: { opening_hours: hours },
            })
          }}
        >
          {halves.map(({ half, min, max }) => {
            const isOpen = Boolean(
              times[half].opens_at || times[half].closes_at
            )
            const input = (field: "opens_at" | "closes_at", action: string) => (
              <Input
                id={field === "opens_at" ? `${id}-${half}` : undefined}
                type="time"
                aria-label={`${halfLabels[half]}, ${action}`}
                min={min}
                max={max}
                required={isOpen}
                value={times[half][field]}
                onChange={(event) =>
                  setTimes({
                    ...times,
                    [half]: { ...times[half], [field]: event.target.value },
                  })
                }
              />
            )
            return (
              <Labelled
                key={half}
                label={halfLabels[half]}
                htmlFor={`${id}-${half}`}
                hint="Để trống nếu buổi này không mở"
              >
                <div className="flex items-center gap-2">
                  {input("opens_at", "mở cửa")}
                  <span aria-hidden>–</span>
                  {input("closes_at", "đóng cửa")}
                </div>
              </Labelled>
            )
          })}
          <fieldset>
            <legend className="px-1 text-xs text-muted-foreground">
              Ngày mở cửa
            </legend>
            <div className="mt-1 grid grid-cols-2 gap-x-3 px-1">
              {weekdays.map(([weekday, name]) => (
                <label
                  key={weekday}
                  className="flex min-h-9 cursor-pointer items-center gap-3 text-sm"
                >
                  <Checkbox
                    checked={open.includes(weekday)}
                    onCheckedChange={(checked) =>
                      setOpen(
                        checked
                          ? [...open, weekday]
                          : open.filter((it) => it !== weekday)
                      )
                    }
                  />
                  {name}
                </label>
              ))}
            </div>
          </fieldset>
          {hours.length === 0 && (
            <p className="px-1 text-sm text-muted-foreground">
              Hãy chọn ít nhất một ngày và nhập giờ của ít nhất một buổi.
            </p>
          )}
          <FormError error={save.error} />
          <DialogFooter>
            <Button
              type="submit"
              disabled={save.isPending || hours.length === 0}
            >
              Lưu
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function ClosureDialog({ onClose }: { onClose: () => void }) {
  const id = useId()
  const [name, setName] = useState("")
  const [from, setFrom] = useState("")
  const [to, setTo] = useState("")
  const [half, setHalf] = useState("whole")
  const [kind, setKind] = useState("legal")
  const add = useChange<{ closed_shifts: number; to_rebook: number }>({
    onDone: ({ closed_shifts, to_rebook }) => {
      toast.success(
        closed_shifts + to_rebook === 0
          ? "Đã thêm ngày nghỉ."
          : `Đã thêm ngày nghỉ. ${closed_shifts} ca đã đóng, ${to_rebook} lịch hẹn chờ lễ tân gọi để dời.`
      )
      onClose()
    },
  })

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Thêm ngày nghỉ</DialogTitle>
          <DialogDescription>
            Ca làm việc trong thời gian này đóng ngay. Lịch hẹn không bị hủy: lễ
            tân có việc gọi từng người bệnh để dời.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            add.mutate({
              method: "POST",
              path: "/api/clinic-closures",
              body: { from, to: to || from, half, kind, name: name.trim() },
            })
          }}
        >
          <Labelled label="Tên ngày nghỉ" htmlFor={`${id}-name`}>
            <Input
              id={`${id}-name`}
              required
              pattern=".*\S.*"
              maxLength={200}
              placeholder="Tết Dương lịch"
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
          </Labelled>
          <div className="grid grid-cols-2 gap-3">
            <Labelled label="Từ ngày" htmlFor={`${id}-from`}>
              <Input
                id={`${id}-from`}
                type="date"
                required
                min={clinicToday()}
                value={from}
                onChange={(event) => setFrom(event.target.value)}
              />
            </Labelled>
            <Labelled
              label="Đến hết ngày (không bắt buộc)"
              htmlFor={`${id}-to`}
              hint="Để trống nếu chỉ nghỉ một ngày"
            >
              <Input
                id={`${id}-to`}
                type="date"
                min={from || clinicToday()}
                value={to}
                onChange={(event) => setTo(event.target.value)}
              />
            </Labelled>
          </div>
          <Labelled label="Thời gian nghỉ" htmlFor={`${id}-half`}>
            <NativeSelect
              id={`${id}-half`}
              className="w-full"
              value={half}
              onChange={(event) => setHalf(event.target.value)}
            >
              {Object.entries(halfLabels).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          <Labelled
            label="Loại"
            htmlFor={`${id}-kind`}
            hint="Hạn theo luật chỉ bỏ qua ngày lễ theo luật, không bỏ qua ngày phòng khám tự nghỉ."
          >
            <NativeSelect
              id={`${id}-kind`}
              className="w-full"
              value={kind}
              onChange={(event) => setKind(event.target.value)}
            >
              {Object.entries(kindLabels).map(([value, label]) => (
                <NativeSelectOption key={value} value={value}>
                  {label}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </Labelled>
          <FormError error={add.error} />
          <RequiredNote />
          <DialogFooter>
            <Button type="submit" disabled={add.isPending}>
              Thêm ngày nghỉ
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function RemoveDialog({
  closure,
  onClose,
}: {
  closure: ClinicClosure
  onClose: () => void
}) {
  const remove = useChange({ success: "Đã xóa ngày nghỉ.", onDone: onClose })
  return (
    <AlertDialog
      open
      onOpenChange={(isOpen) => !isOpen && !remove.isPending && onClose()}
    >
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>
            Xóa ngày nghỉ {formatDate(closure.day)}?
          </AlertDialogTitle>
          <AlertDialogDescription>
            Các ca đã đóng không tự mở lại. Hãy xếp ca mới và báo lễ tân nếu
            lịch hẹn không cần dời nữa.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <FormError error={remove.error} />
        <AlertDialogFooter>
          <AlertDialogCancel disabled={remove.isPending}>
            Giữ ngày nghỉ
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={remove.isPending}
            onClick={() =>
              remove.mutate({
                method: "DELETE",
                path: `/api/clinic-closures/${closure.id}`,
              })
            }
          >
            Xóa ngày nghỉ
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
