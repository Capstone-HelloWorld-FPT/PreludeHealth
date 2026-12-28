import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { Loaded, formatTime } from "@/features/home"
import type { Person } from "@/features/home"

import { patientQueries } from "../api/patients"
import type { FreeSlot } from "../api/patients"

/** The free slots of a day, of one member of the staff or of every doctor. */
export function SlotPicker({
  date,
  staff,
  value,
  onChange,
}: {
  date: string
  staff?: Person
  value: FreeSlot | null
  onChange: (slot: FreeSlot) => void
}) {
  const slots = useQuery({
    ...patientQueries.freeSlots(date, staff?.id),
    enabled: date !== "",
  })

  return (
    <Loaded query={slots}>
      {(list) =>
        list.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            {staff?.full_name ?? "Phòng khám"} không có khung giờ trống trong
            ngày này.
          </p>
        ) : (
          <fieldset>
            <legend className="px-1 text-xs text-muted-foreground">
              Khung giờ trống của {staff?.full_name ?? "tất cả bác sĩ"}
            </legend>
            <div className="mt-1 grid grid-cols-4 gap-1.5 sm:grid-cols-6">
              {list.map((free) => (
                <Button
                  key={`${free.shift_id}${free.starts_at}`}
                  variant={isSame(value, free) ? "default" : "outline"}
                  aria-pressed={isSame(value, free)}
                  className="tabular-nums"
                  onClick={() => onChange(free)}
                >
                  {formatTime(free.starts_at)}
                </Button>
              ))}
            </div>
          </fieldset>
        )
      }
    </Loaded>
  )
}

const isSame = (a: FreeSlot | null, b: FreeSlot) =>
  a?.shift_id === b.shift_id && a.starts_at === b.starts_at
