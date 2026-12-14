import { createContext, use } from "react"
import type { ReactNode } from "react"
import type { Components } from "react-markdown"

import type { Passage } from "../types"
import { Prose } from "./prose"

const CITATION = /\[\d+(?:\s*,\s*\d+)*\]/g

const numbersIn = (citation: string) =>
  citation.match(/\d+/g)?.map(Number) ?? []

/** The passages that `[1]` or `[2, 3]` point at. */
export const citedNumbers = (text: string) =>
  new Set(text.match(CITATION)?.flatMap(numbersIn))

type Sources = {
  found: Map<number, Passage>
  onCite: (number: number) => void
}

const SourcesContext = createContext<Sources>({
  found: new Map(),
  onCite: () => {},
})

/** The model's Markdown, with its citations as buttons. */
export function Answer({ text, ...sources }: Sources & { text: string }) {
  // Citations become the only links, so that nothing else the model writes can be followed.
  const markdown = text.replace(CITATION, (citation) =>
    numbersIn(citation)
      .map((number) => `[${number}](#${number})`)
      .join("")
  )

  return (
    <SourcesContext value={sources}>
      <Prose components={COMPONENTS}>{markdown}</Prose>
    </SourcesContext>
  )
}

const COMPONENTS: Components = { a: Citation }

function Citation({ href, children }: { href?: string; children?: ReactNode }) {
  const { found, onCite } = use(SourcesContext)
  const number = Number(href?.replace(/^#/, ""))
  if (!number) return children

  return (
    <button
      type="button"
      disabled={!found.has(number)}
      aria-label={`Show source ${number}`}
      className="mx-0.5 cursor-pointer rounded-md bg-muted px-1 text-xs font-medium text-primary outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-default disabled:text-destructive disabled:line-through"
      onClick={() => onCite(number)}
    >
      {number}
    </button>
  )
}
