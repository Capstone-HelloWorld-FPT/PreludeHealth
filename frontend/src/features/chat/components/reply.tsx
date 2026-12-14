import { useState } from "react"
import {
  BookOpenIcon,
  BrainIcon,
  CircleAlertIcon,
  SearchIcon,
} from "lucide-react"

import { Alert, AlertDescription } from "@/components/ui/alert"
import { Message, MessageContent } from "@/components/ui/message"
import {
  Trace,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
  TraceDescription,
  TraceIcon,
  TraceLine,
  TraceTitle,
} from "@/components/ui/trace"

import type { ChatMessage, ChatPart, Passage, SearchPart } from "../types"
import { Answer, citedNumbers } from "./answer"
import { PdfLink, Source } from "./source"

export function Reply({
  message,
  streaming,
}: {
  message: ChatMessage
  streaming: boolean
}) {
  const [open, setOpen] = useState<number>()
  const { parts, metadata } = message

  const found = new Map(
    parts
      .flatMap((part) =>
        part.type === "tool-searchGuidelines" &&
        part.state === "output-available"
          ? part.output
          : []
      )
      .map((passage) => [passage.number, passage])
  )
  const text = parts
    .map((part) => (part.type === "text" ? part.text : ""))
    .join("")
  const cited = citedNumbers(text)
  const sources = [...found.values()].filter(({ number }) => cited.has(number))
  const sourceId = (number: number) => `source-${message.id}-${number}`

  return (
    <Message>
      <MessageContent>
        <Trace aria-busy={streaming}>
          {parts.map((part, index) => (
            <Part
              key={index}
              part={part}
              last={index === parts.length - 1}
              found={found}
              onCite={(number) => {
                setOpen(number)
                document
                  .getElementById(sourceId(number))
                  ?.scrollIntoView({ block: "start", behavior: "smooth" })
              }}
            />
          ))}
        </Trace>

        {!streaming && sources.length > 0 && (
          <Trace>
            <TraceLine>
              <TraceIcon>
                <BookOpenIcon />
              </TraceIcon>
              <TraceTitle>Sources</TraceTitle>
            </TraceLine>
            <ol className="space-y-2">
              {sources.map((passage) => (
                <Source
                  key={passage.number}
                  id={sourceId(passage.number)}
                  passage={passage}
                  open={open === passage.number}
                  onOpenChange={(next) =>
                    setOpen(next ? passage.number : undefined)
                  }
                />
              ))}
            </ol>
          </Trace>
        )}

        {!streaming && metadata?.supported === false && (
          <Alert>
            <CircleAlertIcon aria-hidden />
            <AlertDescription>
              {text
                ? "No guideline passage backs this reply. Don't rely on it for care."
                : "The assistant gave no answer. Try asking in another way."}
            </AlertDescription>
          </Alert>
        )}
      </MessageContent>
    </Message>
  )
}

function Part({
  part,
  last,
  found,
  onCite,
}: {
  part: ChatPart
  last: boolean
  found: Map<number, Passage>
  onCite: (number: number) => void
}) {
  switch (part.type) {
    case "reasoning":
      // The model's server may only close its thoughts once the whole step is over.
      return part.text ? (
        <Reasoning
          text={part.text}
          running={last && part.state === "streaming"}
        />
      ) : null
    case "tool-searchGuidelines":
      return <Search part={part} />
    case "text":
      return <Answer text={part.text} found={found} onCite={onCite} />
    default:
      return null
  }
}

function Reasoning({ text, running }: { text: string; running: boolean }) {
  return (
    <TraceCollapsible>
      <TraceCollapsibleTrigger>
        <TraceLine status={running ? "running" : undefined}>
          <TraceIcon>
            <BrainIcon />
          </TraceIcon>
          <TraceTitle>{running ? "Thinking" : "Thoughts"}</TraceTitle>
        </TraceLine>
      </TraceCollapsibleTrigger>
      <TraceCollapsibleContent className="whitespace-pre-wrap">
        {text}
      </TraceCollapsibleContent>
    </TraceCollapsible>
  )
}

function Search({ part }: { part: SearchPart }) {
  const query = part.input?.query

  if (part.state === "output-error") {
    return (
      <TraceLine status="error">
        <TraceIcon>
          <CircleAlertIcon />
        </TraceIcon>
        <TraceTitle>Couldn&apos;t search for “{query}”</TraceTitle>
      </TraceLine>
    )
  }
  if (part.state !== "output-available") {
    return (
      <TraceLine status="running">
        <TraceIcon>
          <SearchIcon />
        </TraceIcon>
        <TraceTitle>Searching for “{query}”</TraceTitle>
      </TraceLine>
    )
  }

  const { output } = part
  return (
    <TraceCollapsible>
      <TraceCollapsibleTrigger disabled={output.length === 0}>
        <TraceLine>
          <TraceIcon>
            <SearchIcon />
          </TraceIcon>
          <TraceTitle>Searched for “{query}”</TraceTitle>
          <TraceDescription>
            {output.length === 1 ? "1 passage" : `${output.length} passages`}
          </TraceDescription>
        </TraceLine>
      </TraceCollapsibleTrigger>
      <TraceCollapsibleContent>
        <ul className="space-y-1">
          {output.map((passage) => (
            <li
              key={passage.number}
              className="flex items-baseline justify-between gap-3"
            >
              <span>
                {passage.number}. {passage.heading}
              </span>
              <PdfLink passage={passage} />
            </li>
          ))}
        </ul>
      </TraceCollapsibleContent>
    </TraceCollapsible>
  )
}
