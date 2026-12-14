import { createContext, use } from "react"
import type { ReactNode } from "react"
import type { Components } from "react-markdown"

import type { Passage } from "../types"
import { Prose } from "./prose"

// Bare numbers are citations the model made up: they show as struck out.
const CITATION = /\[(?:k[0-9a-f]{4}|\d+)(?:\s*,\s*(?:k[0-9a-f]{4}|\d+))*\]/g

const idsIn = (citation: string) => citation.match(/\w+/g) ?? []

/** The passages that `[k2f9c]` or `[k2f9c, k81b3]` point at, in order: readers see them as 1, 2, 3… */
export const citedIds = (text: string) => [
  ...new Set(text.match(CITATION)?.flatMap(idsIn)),
]

type Sources = {
  found: Map<string, Passage>
  cited: Array<string>
  onCite: (id: string) => void
}

const SourcesContext = createContext<Sources>({
  found: new Map(),
  cited: [],
  onCite: () => {},
})

/** The model's Markdown, with its citations as buttons. */
export function Answer({ text, ...sources }: Sources & { text: string }) {
  // Citations become the only links, so that nothing else the model writes can be followed.
  const markdown = text.replace(CITATION, (citation) =>
    idsIn(citation)
      .map((id) => `[${id}](#${id})`)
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
  const { found, cited, onCite } = use(SourcesContext)
  const id = href?.replace(/^#/, "")
  if (!id) return children
  const number = cited.indexOf(id) + 1

  return (
    <button
      type="button"
      disabled={!found.has(id)}
      aria-label={`Show source ${number}`}
      className="mx-0.5 cursor-pointer rounded-md bg-muted px-1 text-xs font-medium text-primary outline-none hover:underline focus-visible:ring-3 focus-visible:ring-ring/30 disabled:cursor-default disabled:text-destructive disabled:line-through"
      onClick={() => onCite(id)}
    >
      {number}
    </button>
  )
}
