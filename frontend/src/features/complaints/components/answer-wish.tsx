import { useId } from "react"

import { Input } from "@/components/ui/input"
import { Choice, Labelled, ToldNote, toldViaLabels } from "@/features/home"
import type { ToldVia } from "@/features/home"

export type Wish = { via: ToldVia | null; contact: string | null }

export const noWish: Wish = { via: null, contact: null }

const senderNotes: Record<ToldVia, string> = {
  app: "Bạn nhận thông báo và đọc câu trả lời ngay trong ứng dụng, xem lại lúc nào cũng được.",
  phone:
    "Phòng khám gọi vào số bạn ghi để trả lời. Câu trả lời vẫn được lưu trong ứng dụng để bạn đọc lại.",
  paper:
    "Phòng khám gửi thư trả lời tới địa chỉ bạn ghi, hoặc bạn đến nhận tại quầy lễ tân.",
}

const aboutHeadNotes: Record<ToldVia, string> = {
  ...senderNotes,
  app: "Bạn nhận thông báo trong ứng dụng khi phòng khám trả lời.",
  phone: "Phòng khám gọi vào số bạn ghi để trả lời.",
}

const deskNotes: Record<ToldVia, string> = {
  app: "",
  phone: "Phòng khám gọi vào số ghi ở đây để trả lời người khiếu nại.",
  paper:
    "Phòng khám gửi thư trả lời tới địa chỉ ghi ở đây, hoặc người khiếu nại đến nhận tại quầy lễ tân.",
}

export function wishBody(wish: Wish, knownPhone?: string | null) {
  const usual = wish.via === "phone" ? (knownPhone ?? "") : ""
  return {
    wanted_via: wish.via,
    wanted_contact: (wish.contact ?? usual).trim() || null,
  }
}

export function AnswerWishFields({
  wish,
  onChange,
  knownPhone,
  notes,
  isForStaff = false,
}: {
  wish: Wish
  onChange: (wish: Wish) => void
  knownPhone?: string | null
  notes: Record<ToldVia, string>
  isForStaff?: boolean
}) {
  const id = useId()
  const { app, ...atDesk } = toldViaLabels
  const usual = wish.via === "phone" ? (knownPhone ?? "") : ""
  const contact = wish.contact ?? usual
  const collector = isForStaff ? "người khiếu nại" : "bạn"

  return (
    <div className="space-y-2">
      <Choice
        label={
          isForStaff
            ? "Người khiếu nại muốn nhận câu trả lời qua đâu?"
            : "Bạn muốn nhận câu trả lời qua đâu?"
        }
        required
        isStacked
        name="wanted-via"
        error="Hãy chọn một cách nhận câu trả lời."
        options={(isForStaff ? atDesk : toldViaLabels) as typeof toldViaLabels}
        value={wish.via}
        onChange={(via) => onChange({ via, contact: null })}
      />
      <ToldNote>{wish.via && notes[wish.via]}</ToldNote>
      {wish.via === "phone" && (
        <Labelled
          label="Số điện thoại để phòng khám gọi"
          htmlFor={id}
          error="Hãy nhập số điện thoại đúng, gồm 8 đến 15 chữ số."
        >
          <Input
            id={id}
            type="tel"
            required
            pattern="[ .\-]*\+?(?:[ .\-]*[0-9]){8,15}[ .\-]*"
            maxLength={20}
            value={contact}
            onChange={(event) =>
              onChange({ ...wish, contact: event.target.value })
            }
          />
        </Labelled>
      )}
      {wish.via === "paper" && (
        <Labelled
          label="Địa chỉ nhận thư trả lời"
          htmlFor={id}
          hint={`Để trống nếu ${collector} đến quầy lấy thư.`}
        >
          <Input
            id={id}
            maxLength={300}
            value={contact}
            onChange={(event) =>
              onChange({ ...wish, contact: event.target.value })
            }
          />
        </Labelled>
      )}
    </div>
  )
}

export const answerNotes = {
  sender: senderNotes,
  aboutHead: aboutHeadNotes,
  desk: deskNotes,
}
