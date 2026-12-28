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
  onSend,
  onStop,
}: {
  busy: boolean
  onSend: (text: string) => void
  onStop: () => void
}) {
  const [text, setText] = useState("")
  const ready = text.trim() !== "" && !busy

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
      <InputGroup>
        <InputGroupTextarea
          autoFocus
          aria-label="Question"
          placeholder="Ask about a condition or a technique"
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
              aria-label="Stop"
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
              aria-label="Send"
              disabled={!ready}
            >
              <ArrowUpIcon aria-hidden />
            </InputGroupButton>
          )}
        </InputGroupAddon>
      </InputGroup>
      <p className="px-10 pt-2 text-center text-xs text-muted-foreground md:px-0">
        Don&apos;t include anything that identifies a patient. AI can make
        mistakes: check the passages before relying on a reply.
      </p>
    </form>
  )
}
