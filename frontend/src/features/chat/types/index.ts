import type { UIMessage } from "ai"

import type { Symptom } from "@/features/home"

export type AskedPatient = {
  id: string
  full_name: string
  may_ask_about: boolean
  reason: "not_agreed" | "not_shared" | null
  groups: Array<string>
}

export type Availability = {
  may_ask: boolean
  reason: "ai_off" | "not_agreed" | "not_allowed" | null
  patients: Array<AskedPatient>
}

export type EmergencySignOutcome = {
  guidance: "call_113"
  alert: "sent" | "not_needed" | "choose_patient" | "no_episode"
  patients: Array<{ id: string; full_name: string }>
}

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
  {
    emergencySign: { symptoms: Array<Symptom> }
  },
  {
    searchGuidelines: {
      input: { query: string }
      output: Array<Passage>
    }
  }
>

export type ChatPart = ChatMessage["parts"][number]
export type SearchPart = Extract<ChatPart, { type: "tool-searchGuidelines" }>
