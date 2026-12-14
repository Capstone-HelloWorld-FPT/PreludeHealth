import { useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { ExternalLinkIcon } from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"

import { askGuidelines } from "../../api/management"
import { errorMessage } from "../shared/format"
import { pages } from "./labels"
import type { GuidelineAnswer, GuidelinePassage } from "../../types"

export function AskPage() {
  const [question, setQuestion] = useState("")
  const ask = useMutation({ mutationFn: askGuidelines })
  const ready = question.trim() !== "" && !ask.isPending

  return (
    <div className="mx-auto flex w-full max-w-3xl flex-col gap-6 p-4 md:p-6">
      <form
        className="space-y-3"
        onSubmit={(event) => {
          event.preventDefault()
          if (ready) ask.mutate(question.trim())
        }}
      >
        <label htmlFor="question" className="font-semibold">
          Ask the published guidelines
        </label>
        <Textarea
          id="question"
          rows={3}
          maxLength={1000}
          placeholder="Chống chỉ định của điện xung là gì?"
          value={question}
          onChange={(event) => setQuestion(event.target.value)}
          onKeyDown={(event) => {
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
        <div className="flex items-center justify-between gap-3">
          <p className="text-xs text-muted-foreground">
            Don&apos;t include anything that identifies a patient.
          </p>
          <Button type="submit" disabled={!ready}>
            {ask.isPending ? "Searching…" : "Ask"}
          </Button>
        </div>
      </form>

      <div aria-live="polite">
        {ask.isError && (
          <Alert variant="destructive">
            <AlertDescription>{errorMessage(ask.error)}</AlertDescription>
          </Alert>
        )}
        {ask.isSuccess && <Reply reply={ask.data} />}
      </div>
    </div>
  )
}

const WITHOUT_ANSWER = {
  not_found: "The published guidelines don't seem to answer this.",
  unavailable: "No written answer is available right now.",
}

function Reply({ reply }: { reply: GuidelineAnswer }) {
  const { status, answer, passages } = reply

  return (
    <div className="space-y-6">
      {status === "answered" && answer ? (
        <div className="space-y-2">
          <p className="leading-relaxed whitespace-pre-wrap">
            <Cited text={answer} />
          </p>
          <p className="text-xs text-muted-foreground">
            Written by AI from the passages below. Check them before relying on
            it.
          </p>
        </div>
      ) : (
        <p className="text-sm">
          {status !== "answered" && WITHOUT_ANSWER[status]}
          {passages.length > 0 && " These passages come closest."}
        </p>
      )}

      {passages.length > 0 && (
        <ol className="space-y-3">
          {passages.map((passage) => (
            <Passage key={passage.number} passage={passage} />
          ))}
        </ol>
      )}
    </div>
  )
}

/** Turns `[1]` and `[2, 3]` into links to the passages. */
function Cited({ text }: { text: string }) {
  return text.split(/(\[\d+(?:\s*,\s*\d+)*\])/).map((part, index) =>
    index % 2 === 0
      ? part
      : part.match(/\d+/g)?.map((number) => (
          <a
            key={`${index}-${number}`}
            href={`#passage-${number}`}
            className="mx-0.5 rounded-md bg-muted px-1 text-xs font-medium text-primary hover:underline"
          >
            {number}
          </a>
        ))
  )
}

function Passage({ passage }: { passage: GuidelinePassage }) {
  return (
    <li
      id={`passage-${passage.number}`}
      className="scroll-mt-4 rounded-2xl border p-4 text-sm target:border-primary"
    >
      <div className="mb-2 flex items-start justify-between gap-3">
        <p>
          <span className="font-medium">
            {passage.number}. {passage.heading}
          </span>
          <span className="block text-xs text-muted-foreground">
            {passage.document_number} · {passage.title}
          </span>
        </p>
        <a
          href={`/api/guideline-files/${passage.file_id}#page=${passage.first_page}`}
          target="_blank"
          rel="noreferrer"
          className="flex shrink-0 items-center gap-1 text-xs text-primary hover:underline"
        >
          PDF, {pages(passage.first_page, passage.last_page)}
          <ExternalLinkIcon aria-hidden className="size-3" />
        </a>
      </div>
      <p className="break-words whitespace-pre-wrap">{passage.content}</p>
    </li>
  )
}
