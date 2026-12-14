import type {
  GuidelineKind,
  GuidelineValidity,
  RevisionStatus,
} from "../../types"

export const KIND_LABELS: Record<GuidelineKind, string> = {
  treatment: "Diagnosis and treatment",
  procedure: "Technical procedures",
}

export const VALIDITY_LABELS: Record<GuidelineValidity, string> = {
  in_force: "In force",
  upcoming: "Not yet in force",
  replaced: "Replaced",
}

export const REVISION_LABELS: Record<RevisionStatus, string> = {
  draft: "Drafting in Studio",
  in_review: "Waiting for approval",
  approved: "Ready to publish",
  published: "Published",
  archived: "Archived",
}

export const pages = (first: number, last: number) =>
  first === last ? `page ${first}` : `pages ${first}–${last}`

export const count = (total: number, noun: string) =>
  `${total} ${noun}${total === 1 ? "" : "s"}`
