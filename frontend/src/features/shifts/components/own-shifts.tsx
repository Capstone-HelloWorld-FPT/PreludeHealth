import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { ApiError } from "@/features/auth"
import {
  FormError,
  Group,
  GroupNote,
  Labelled,
  Loaded,
  addDays,
  clinicToday,
  dayOf,
  errorMessage,
  formatDay,
  formatTime,
  toInstant,
  useChange,
} from "@/features/home"

import { ownShiftsQuery } from "../api/shifts"
import type { Shift } from "../api/shifts"
import { TimeRange } from "./time-range"

const daysAhead = 60

const when = ({ starts_at, ends_at }: { starts_at: string; ends_at: string }) =>
  `${formatDay(dayOf(starts_at))}, ${formatTime(starts_at)} – ${formatTime(ends_at)}`

/** The caller's own shifts. A collaborator also offers free time here, and confirms the shifts they are given. */
export function OwnShifts({
  seesEverybody,
}: {
  /** Then the table shows the shifts of whoever isn't a collaborator already. */
  seesEverybody: boolean
}) {
  const today = clinicToday()
  const own = useQuery(ownShiftsQuery(today, addDays(today, daysAhead)))
  const [isOffering, setIsOffering] = useState(false)
  const change = useChange()

  // Somebody may hold the permission without being a doctor or therapist.
  if (own.error instanceof ApiError && own.error.status === 403) {
    return seesEverybody ? null : (
      <div className="mt-8">
        <EmptyState title="Bạn chưa được phân công là bác sĩ hoặc kỹ thuật viên." />
      </div>
    )
  }
  if (seesEverybody && !own.data?.is_collaborator) return null

  const confirm = (shift: Shift) =>
    change.mutate({
      method: "PUT",
      path: `/api/me/shifts/${shift.id}/no-conflict`,
    })

  return (
    <>
      <Group title="Ca sắp tới của tôi" count={own.data?.shifts.length}>
        {change.isError && (
          <GroupNote isAlert>{errorMessage(change.error)}</GroupNote>
        )}
        <Loaded query={own}>
          {({ shifts }) =>
            shifts.length === 0 ? (
              <EmptyState
                title={`Chưa có ca nào trong ${daysAhead} ngày tới`}
              />
            ) : (
              <ul className="divide-y">
                {shifts.map((shift) => (
                  <li
                    key={shift.id}
                    className="flex min-h-11 flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-1.5 text-sm"
                  >
                    <span className="tabular-nums">{when(shift)}</span>
                    {shift.is_confirmed ? (
                      <span className="text-muted-foreground">Đã chốt</span>
                    ) : shift.has_no_conflict ? (
                      <span className="text-muted-foreground">
                        Bạn đã xác nhận, chờ phòng khám chốt
                      </span>
                    ) : (
                      <Button
                        size="sm"
                        aria-label={`Xác nhận không trùng giờ nơi khác: ${when(shift)}`}
                        disabled={change.isPending}
                        onClick={() => confirm(shift)}
                      >
                        Xác nhận không trùng giờ nơi khác
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
            )
          }
        </Loaded>
      </Group>
      {own.data?.is_collaborator && (
        <Group
          title="Giờ rảnh của tôi"
          count={own.data.availabilities.length}
          actions={
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setIsOffering(true)}
            >
              <PlusIcon aria-hidden />
              Gửi giờ rảnh
            </Button>
          }
        >
          {own.data.availabilities.length === 0 ? (
            <GroupNote>
              Phòng khám chỉ xếp ca cho bạn trong giờ rảnh bạn đã gửi.
            </GroupNote>
          ) : (
            <ul className="divide-y">
              {own.data.availabilities.map((it) => (
                <li
                  key={it.id}
                  className="flex min-h-11 items-center justify-between gap-4 px-3 py-1.5 text-sm"
                >
                  <span className="tabular-nums">{when(it)}</span>
                  <Button
                    size="sm"
                    variant="outline"
                    aria-label={`Rút lại giờ rảnh ${when(it)}`}
                    disabled={change.isPending}
                    onClick={() =>
                      change.mutate({
                        method: "DELETE",
                        path: `/api/me/availabilities/${it.id}`,
                      })
                    }
                  >
                    Rút lại
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </Group>
      )}
      {isOffering && <OfferDialog onClose={() => setIsOffering(false)} />}
    </>
  )
}

function OfferDialog({ onClose }: { onClose: () => void }) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [day, setDay] = useState("")
  const [range, setRange] = useState({ from: "", to: "" })
  const offer = useChange({ success: "Đã gửi giờ rảnh.", onDone: onClose })

  return (
    <Dialog open onOpenChange={(isOpen) => !isOpen && onClose()}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader className="pr-8">
          <DialogTitle className="text-lg">Gửi giờ rảnh</DialogTitle>
          <DialogDescription>
            Phòng khám xếp ca trong khoảng này, rồi bạn xác nhận từng ca.
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            offer.mutate({
              method: "POST",
              path: "/api/me/availabilities",
              body: {
                client_key: clientKey,
                starts_at: toInstant(`${day}T${range.from}`),
                ends_at: toInstant(`${day}T${range.to}`),
              },
            })
          }}
        >
          <Labelled label="Ngày" htmlFor={`${id}-day`}>
            <Input
              id={`${id}-day`}
              type="date"
              required
              min={clinicToday()}
              value={day}
              onChange={(event) => setDay(event.target.value)}
            />
          </Labelled>
          <TimeRange id={id} value={range} onChange={setRange} />
          <FormError error={offer.error} />
          <DialogFooter>
            <Button type="submit" disabled={offer.isPending}>
              Gửi
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
