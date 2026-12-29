import { useState } from "react"
import { ArrowUpIcon, SquareIcon } from "lucide-react"

import {
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupTextarea,
} from "@/components/ui/input-group"

export function Composer({
  busy,
  disabledReason,
  onSend,
  onStop,
}: {
  busy: boolean
  disabledReason?: string

  onSend: (text: string) => void
  onStop: () => void
}) {
  const [text, setText] = useState("")
  const isOff = disabledReason !== undefined
  const ready = text.trim() !== "" && !busy && !isOff

  return (
    <form
      className="mx-auto w-full max-w-3xl px-4 pb-4 md:px-6"
      onSubmit={(event) => {
        event.preventDefault()
        if (!ready) return
        onSend(text.trim())
        setText("")
      }}
    >
      {isOff && (
        <p id="chat-off" className="pb-2 text-center text-sm">
          {disabledReason}
        </p>
      )}
      <InputGroup>
        <InputGroupTextarea
          autoFocus
          aria-label="Câu hỏi"
          aria-describedby={isOff ? "chat-off" : undefined}
          disabled={isOff}
          placeholder="Hỏi về một tình trạng hoặc kỹ thuật tập"
          className="max-h-48"
          maxLength={4000}
          value={text}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            // Enter also commits a syllable in Vietnamese input methods.
            if (
              event.key === "Enter" &&
              !event.shiftKey &&
              !event.nativeEvent.isComposing
            ) {
              event.preventDefault()
              event.currentTarget.form?.requestSubmit()
            }
          }}
        />
        <InputGroupAddon align="block-end">
          {busy ? (
            <InputGroupButton
              key="stop"
              className="ml-auto"
              size="icon-sm"
              variant="secondary"
              aria-label="Dừng"
              onClick={onStop}
            >
              <SquareIcon aria-hidden />
            </InputGroupButton>
          ) : (
            <InputGroupButton
              key="send"
              type="submit"
              className="ml-auto"
              size="icon-sm"
              variant="default"
              aria-label="Gửi"
              disabled={!ready}
            >
              <ArrowUpIcon aria-hidden />
            </InputGroupButton>
          )}
        </InputGroupAddon>
      </InputGroup>
      <p className="px-10 pt-2 text-center text-xs text-muted-foreground md:px-0">
        Không nhập thông tin có thể nhận diện người bệnh. AI có thể sai sót: hãy
        kiểm tra lại đoạn trích trước khi áp dụng câu trả lời.
      </p>
    </form>
  )
}
