import { Input } from "@/components/ui/input"
import { Labelled } from "@/features/home"

/** From when to when in one day, as HH:MM. */
export function TimeRange({
  id,
  value,
  onChange,
}: {
  id: string
  value: { from: string; to: string }
  onChange: (value: { from: string; to: string }) => void
}) {
  return (
    <div className="grid grid-cols-2 gap-3">
      <Labelled label="Từ" htmlFor={`${id}-from`}>
        <Input
          id={`${id}-from`}
          type="time"
          required
          value={value.from}
          onChange={(event) => onChange({ ...value, from: event.target.value })}
        />
      </Labelled>
      <Labelled label="Đến" htmlFor={`${id}-to`}>
        <Input
          id={`${id}-to`}
          type="time"
          required
          min={value.from}
          value={value.to}
          onChange={(event) => onChange({ ...value, to: event.target.value })}
        />
      </Labelled>
    </div>
  )
}
