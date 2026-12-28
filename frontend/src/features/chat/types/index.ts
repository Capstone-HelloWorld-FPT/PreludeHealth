import type { UIMessage } from "ai"

/** A part of a published guideline that a search found. */
export interface Passage {
  /** What replies cite, such as `[k2f9c]`. */
  id: string
  document_number: string
  title: string
  /** Its path: `Disease > Section > Subsection`. */
  heading: string
  content: string
  first_page: number
  last_page: number
  file_id: number
}

export type ChatMessage = UIMessage<
  {
    /** Whether the finished reply cites passages it found, and only those. */
    supported: boolean
  },
  never,
  {
    searchGuidelines: {
      input: { query: string }
      output: Array<Passage>
    }
  }
>

export type ChatPart = ChatMessage["parts"][number]
export type SearchPart = Extract<ChatPart, { type: "tool-searchGuidelines" }>
