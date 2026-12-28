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
import { Answer, citedIds } from "./answer"
import { PdfLink, sectionOf, Source } from "./source"

export function Reply({
  message,
  streaming,
}: {
  message: ChatMessage
  streaming: boolean
}) {
  const [open, setOpen] = useState<string>()
  const { parts, metadata } = message

  const found = new Map(
    parts
      .flatMap((part) =>
        part.type === "tool-searchGuidelines" &&
        part.state === "output-available"
          ? part.output
          : []
      )
      .map((passage) => [passage.id, passage])
  )
  const text = parts
    .map((part) => (part.type === "text" ? part.text : ""))
    .join("")
  const cited = citedIds(text)
  const sourceId = (id: string) => `source-${message.id}-${id}`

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
              cited={cited}
              onCite={(id) => {
                setOpen(id)
                document
                  .getElementById(sourceId(id))
                  ?.scrollIntoView({ block: "start", behavior: "smooth" })
              }}
            />
          ))}
        </Trace>

        {!streaming && cited.some((id) => found.has(id)) && (
          <Trace>
            <TraceLine>
              <TraceIcon>
                <BookOpenIcon />
              </TraceIcon>
              <TraceTitle>Sources</TraceTitle>
            </TraceLine>
            <ol className="space-y-2">
              {cited.map((id, index) => {
                const passage = found.get(id)
                return (
                  passage && (
                    <Source
                      key={id}
                      id={sourceId(id)}
                      number={index + 1}
                      passage={passage}
                      open={open === id}
                      onOpenChange={(next) => setOpen(next ? id : undefined)}
                    />
                  )
                )
              })}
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
  cited,
  onCite,
}: {
  part: ChatPart
  last: boolean
  found: Map<string, Passage>
  cited: Array<string>
  onCite: (id: string) => void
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
      return (
        <Answer text={part.text} found={found} cited={cited} onCite={onCite} />
      )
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
              key={passage.id}
              className="flex items-baseline justify-between gap-3"
            >
              <span title={passage.heading}>{sectionOf(passage)}</span>
              <PdfLink passage={passage} />
            </li>
          ))}
        </ul>
      </TraceCollapsibleContent>
    </TraceCollapsible>
  )
}
