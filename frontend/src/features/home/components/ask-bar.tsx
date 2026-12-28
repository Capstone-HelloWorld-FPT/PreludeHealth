import { useId, useState } from "react"
import { useNavigate } from "@tanstack/react-router"
import { ArrowUpIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { askWhenOpened } from "@/features/chat"

/** Opens the chat with a question. */
export function AskBar() {
  const navigate = useNavigate()
  const noteId = useId()
  const [text, setText] = useState("")
  const question = text.trim()

  return (
    <form
      className="-mt-7"
      onSubmit={(event) => {
        event.preventDefault()
        if (!question) return
        askWhenOpened(question)
        void navigate({ to: "/chat" })
      }}
    >
      <div className="flex items-end gap-3 rounded-[1.75rem] border bg-background p-2 pl-6 shadow-md transition-[border-color,box-shadow] focus-within:border-lagoon focus-within:ring-3 focus-within:ring-lagoon/20">
        {/* One line that grows with a longer question. */}
        <textarea
          aria-label="Ask the guidelines"
          aria-describedby={noteId}
          rows={1}
          className="field-sizing-content max-h-40 min-w-0 flex-1 resize-none self-center bg-transparent py-2 text-base outline-none placeholder:truncate placeholder:text-muted-foreground"
          placeholder="Ask about a condition or a technique"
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
        <Button
          type="submit"
          size="icon"
          aria-label="Send"
          className="size-10 rounded-full bg-lagoon hover:bg-lagoon/90 disabled:bg-muted disabled:text-muted-foreground disabled:opacity-100"
          disabled={!question}
        >
          <ArrowUpIcon aria-hidden className="size-5" />
        </Button>
      </div>
      <p id={noteId} className="mt-2 px-6 text-xs text-muted-foreground">
        Don&apos;t include anything that identifies a patient.
      </p>
    </form>
  )
}
