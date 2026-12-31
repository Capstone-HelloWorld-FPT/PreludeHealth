import { useId, useState } from "react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  FormError,
  dayOf,
  formatDay,
  formatTime,
  toInstant,
  useChange,
} from "@/features/home"

import type { Availability, Confirmation, Shift, Staff } from "../api/shifts"
import { TimeRange } from "./time-range"

type Range = { from: string; to: string }

/** The part that both have, or the first one when they share nothing. */
function narrow(range: Range, others: Array<Range>): Range {
  const other = others.find((it) => it.from < range.to && it.to > range.from)
  if (!other) return range
  return {
    from: other.from > range.from ? other.from : range.from,
    to: other.to < range.to ? other.to : range.to,
  }
}

const listed = (ranges: Array<Range>) =>
  ranges.map(({ from, to }) => `${from} – ${to}`).join(", ")

/** Drafts a shift for somebody in one half of a day, or changes, confirms or cancels theirs. */
export function ShiftDialog({
  who,
  date,
  open,
  shift,
  availabilities,
  onClose,
}: {
  who: Staff
  date: string
  /** When the clinic is open then. A shift that exists may be outside it. */
  open: Range | null
  shift?: Shift
  /** Theirs, on any day. */
  availabilities: Array<Availability>
  onClose: () => void
}) {
  const id = useId()
  const weekday = new Date(date).getUTCDay() || 7
  const registered = who.hours
    .filter((it) => it.weekday === weekday)
    .map((it) => ({ from: it.starts_at, to: it.ends_at }))
  const free = availabilities
    .filter((it) => dayOf(it.starts_at) === date)
    .map((it) => ({
      from: formatTime(it.starts_at),
      to: formatTime(it.ends_at),
    }))
  const [saved] = useState<Range>(() =>
    shift
      ? { from: formatTime(shift.starts_at), to: formatTime(shift.ends_at) }
      : narrow(narrow(open ?? { from: "", to: "" }, registered), free)
  )
  const [range, setRange] = useState(saved)
  const save = useChange({
    success: shift ? "Đã đổi giờ ca làm việc." : "Đã thêm ca nháp.",
    onDone: onClose,
  })
  const cancel = useChange({
    success: "Đã bỏ ca làm việc.",
    onDone: onClose,
  })
  const [refusal, setRefusal] = useState("")
  const confirm = useChange<Confirmation>({
    onDone: ({ refused }) => {
      if (refused.length > 0) return setRefusal(refused[0].message)
      toast.success("Đã chốt ca làm việc.")
      onClose()
    },
  })
  const isPending = save.isPending || cancel.isPending || confirm.isPending
  const isChanged = range.from !== saved.from || range.to !== saved.to
  const times = {
    starts_at: () => toInstant(`${date}T${range.from}`),
    ends_at: () => toInstant(`${date}T${range.to}`),
  }

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">{who.full_name}</DialogTitle>
          <DialogDescription>
            {formatDay(date)}. {describe(who, shift)}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            const body = {
              starts_at: times.starts_at(),
              ends_at: times.ends_at(),
            }
            save.mutate(
              shift
                ? { method: "PUT", path: `/api/shifts/${shift.id}`, body }
                : {
                    method: "POST",
                    path: "/api/shifts",
                    body: {
                      ...body,
                      client_key: crypto.randomUUID(),
                      staff_id: who.id,
                    },
                  }
            )
          }}
        >
          <TimeRange id={id} value={range} onChange={setRange} />
          <div className="space-y-1 px-1 text-sm text-muted-foreground">
            <p>
              Giờ đăng ký hành nghề:{" "}
              {listed(registered) || "không có trong ngày này"}
            </p>
            {who.is_collaborator && (
              <p>Giờ rảnh đã gửi: {listed(free) || "chưa có trong ngày này"}</p>
            )}
            {shift && shift.booked > 0 && (
              <p>
                Ca có {shift.booked} lịch hẹn. Giờ mới phải giữ được các lịch
                này.
              </p>
            )}
          </div>
          {refusal && <FormError error={new Error(refusal)} />}
          <FormError error={save.error ?? cancel.error ?? confirm.error} />
          <DialogFooter>
            {shift && (
              <Button
                variant="destructive"
                className="sm:mr-auto"
                disabled={isPending}
                onClick={() =>
                  cancel.mutate({
                    method: "DELETE",
                    path: `/api/shifts/${shift.id}`,
                  })
                }
              >
                Bỏ ca
              </Button>
            )}
            <Button
              type="submit"
              variant={shift ? "outline" : "default"}
              disabled={isPending || (shift && !isChanged)}
            >
              {shift ? "Lưu giờ mới" : "Thêm ca nháp"}
            </Button>
            {shift && !shift.is_confirmed && (
              <Button
                disabled={
                  isPending ||
                  isChanged ||
                  (who.is_collaborator && !shift.has_no_conflict)
                }
                onClick={() =>
                  confirm.mutate({
                    method: "PUT",
                    path: "/api/shifts/confirmations",
                    body: { shift_ids: [shift.id] },
                  })
                }
              >
                Chốt ca
              </Button>
            )}
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function describe(who: Staff, shift?: Shift) {
  if (!shift) return "Ca nháp chưa dùng để đặt lịch cho đến khi được chốt."
  if (shift.is_confirmed) return "Ca đã chốt."
  if (who.is_collaborator && !shift.has_no_conflict)
    return "Ca nháp, đang chờ người cộng tác xác nhận không trùng giờ nơi khác."
  return "Ca nháp, chưa dùng để đặt lịch."
}
