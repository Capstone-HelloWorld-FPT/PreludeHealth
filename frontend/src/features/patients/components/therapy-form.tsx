import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { ClipboardListIcon } from "lucide-react"

import { EmptyState } from "@/components/empty-state"
import { Button } from "@/components/ui/button"
import { DialogFooter } from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { NativeSelect, NativeSelectOption } from "@/components/ui/native-select"
import {
  FormError,
  Labelled,
  Loaded,
  clinicToday,
  skillLabels,
  useChange,
} from "@/features/home"

import { patientQueries } from "../api/patients"
import type { EpisodeOrder, FreeSlot } from "../api/patients"
import { SlotPicker } from "./slot-picker"

/** Books a session with the therapist of one of the patient's orders. */
export function TherapyForm({
  episodeId,
  onDone,
}: {
  episodeId: string
  onDone: () => void
}) {
  const orders = useQuery(patientQueries.orders(episodeId))
  return (
    <Loaded query={orders}>
      {(list) => {
        const assigned = list.filter((order) => order.status === "assigned")
        return assigned.length === 0 ? (
          <EmptyState
            icon={ClipboardListIcon}
            title="Chưa có chỉ định tập nào được giao kỹ thuật viên"
            description="Bác sĩ chính ra chỉ định, sau đó sẽ có người phân công kỹ thuật viên."
          />
        ) : (
          <SessionForm orders={assigned} onDone={onDone} />
        )
      }}
    </Loaded>
  )
}

function SessionForm({
  orders,
  onDone,
}: {
  orders: Array<EpisodeOrder>
  onDone: () => void
}) {
  const id = useId()
  const [clientKey] = useState(() => crypto.randomUUID())
  const [orderId, setOrderId] = useState(orders[0].id)
  const [date, setDate] = useState(clinicToday())
  const [slot, setSlot] = useState<FreeSlot | null>(null)
  const book = useChange({ success: "Đã đặt buổi tập.", onDone })
  const order = orders.find((it) => it.id === orderId) ?? orders[0]

  return (
    <form
      className="space-y-4"
      onSubmit={(event) => {
        event.preventDefault()
        book.mutate({
          method: "POST",
          path: "/api/therapy-sessions",
          body: {
            client_key: clientKey,
            order_id: order.id,
            shift_id: slot?.shift_id,
            starts_at: slot?.starts_at,
          },
        })
      }}
    >
      <div className="grid grid-cols-2 gap-4">
        <Labelled label="Chỉ định" htmlFor={`${id}-order`}>
          <NativeSelect
            id={`${id}-order`}
            className="w-full"
            value={order.id}
            onChange={(event) => {
              setOrderId(event.target.value)
              setSlot(null)
            }}
          >
            {orders.map((it) => (
              <NativeSelectOption key={it.id} value={it.id}>
                {skillLabels[it.skill]}
                {it.kind === "assessment" && " (lượng giá)"}
              </NativeSelectOption>
            ))}
          </NativeSelect>
        </Labelled>
        <Labelled label="Ngày" htmlFor={`${id}-date`}>
          <Input
            id={`${id}-date`}
            type="date"
            required
            min={clinicToday()}
            value={date}
            onChange={(event) => {
              setDate(event.target.value)
              setSlot(null)
            }}
          />
        </Labelled>
      </div>
      <SlotPicker
        date={date}
        staff={order.therapist ?? undefined}
        value={slot}
        onChange={setSlot}
      />
      <FormError error={book.error} />
      <DialogFooter>
        <Button type="submit" disabled={book.isPending || !slot}>
          Đặt lịch
        </Button>
      </DialogFooter>
    </form>
  )
}
