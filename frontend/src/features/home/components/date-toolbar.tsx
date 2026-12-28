import { useState } from "react"
import { vi } from "react-day-picker/locale"
import {
  ChevronDownIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
} from "lucide-react"

import { Button } from "@/components/ui/button"
import { Calendar } from "@/components/ui/calendar"
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from "@/components/ui/popover"

import { addDays, clinicToday } from "../clinic-time"

/** Moves a list of bookings. The title opens a month to pick a day from. */
export function DateToolbar({
  title,
  day,
  step,
  onDay,
}: {
  title: string
  day: string
  /** How many days an arrow moves. */
  step: 1 | 7
  /** Null goes back to today. */
  onDay: (day: string | null) => void
}) {
  const [isOpen, setIsOpen] = useState(false)
  const selected = toDate(day)

  return (
    <div className="flex items-center gap-1">
      <Popover open={isOpen} onOpenChange={setIsOpen}>
        <PopoverTrigger
          render={
            <Button
              variant="ghost"
              className="-ml-3 h-10 min-w-0 shrink text-base font-semibold tracking-tight"
            />
          }
        >
          <h2 className="truncate">{title}</h2>
          <ChevronDownIcon aria-hidden className="size-4" />
        </PopoverTrigger>
        <PopoverContent align="start" className="w-auto p-1">
          <Calendar
            mode="single"
            required
            locale={vi}
            weekStartsOn={1}
            today={toDate(clinicToday())}
            defaultMonth={selected}
            selected={selected}
            onSelect={(date) => {
              onDay(toDay(date))
              setIsOpen(false)
            }}
          />
        </PopoverContent>
      </Popover>
      <Button
        variant="outline"
        className="ml-auto shrink-0"
        onClick={() => onDay(null)}
      >
        Hôm nay
      </Button>
      <Button
        variant="ghost"
        size="icon"
        aria-label={`${step === 1 ? "Ngày" : "Tuần"} trước`}
        onClick={() => onDay(addDays(day, -step))}
      >
        <ChevronLeftIcon aria-hidden />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        aria-label={`${step === 1 ? "Ngày" : "Tuần"} sau`}
        onClick={() => onDay(addDays(day, step))}
      >
        <ChevronRightIcon aria-hidden />
      </Button>
    </div>
  )
}

// The picker works with the browser's own days.
function toDate(day: string) {
  const [year, month, date] = day.split("-").map(Number)
  return new Date(year, month - 1, date)
}

const toDay = (date: Date) => new Intl.DateTimeFormat("en-CA").format(date)
