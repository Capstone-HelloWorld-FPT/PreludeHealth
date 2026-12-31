import type { AuthUser } from "@/features/auth"

/** Key/value scope of a grant, such as `{ clinic_id: "2" }`. Empty means global. */
export type PermissionContext = Record<string, string>

export interface PermissionDefinition {
  node: string
  module: string
  label: string
  description: string
  sensitive: boolean
}

export interface PermissionModule {
  key: string
  label: string
  wildcard: string
  permissions: Array<PermissionDefinition>
}

export interface PermissionCatalog {
  super_wildcard: string
  modules: Array<PermissionModule>
}

/** A permission node set on a user or a role: an exact node or a wildcard. */
export interface PermissionNode {
  id: number
  node: string
  allowed: boolean
  context: PermissionContext
  expires_at?: string
}

export interface RoleParentLink {
  id: number
  parent_role_id: number
  context: PermissionContext
  expires_at?: string
}

export interface RoleSummary {
  id: number
  name: string
  label: string
  description?: string
  weight: number
  /** Every account holds this role implicitly, and it can't be deleted or assigned. */
  is_default: boolean
  created_at: string
}

export interface Role extends RoleSummary {
  parents: Array<RoleParentLink>
  permissions: Array<PermissionNode>
}

export interface ManagedUser extends AuthUser {
  /** Listed in the server's SUPER_ADMINS: every permission, and read-only here. */
  is_super_admin: boolean
  /** They sign in, but may do nothing as staff. */
  is_work_locked: boolean
  /** Created by the clinic, and has no password yet. */
  is_awaiting_activation: boolean
  roles: Array<RoleSummary>
}

/** A role the user holds; `id` is the membership's own id. */
export interface Membership {
  id: number
  role: RoleSummary
  context: PermissionContext
  expires_at?: string
}

export type DecisionSource =
  | { type: "super_admin" }
  | { type: "direct_account" }
  | { type: "role"; name: string; weight: number }

export interface PermissionDecision {
  node: string
  allowed: boolean
  matched_pattern: string | null
  source: DecisionSource | null
  expires_at: string | null
}

export interface UserAccess {
  account: ManagedUser
  roles: Array<Membership>
  direct_permissions: Array<PermissionNode>
  decisions: Array<PermissionDecision>
}

export interface NodeGrantPayload {
  node: string
  allowed: boolean
  expires_at?: string
}

export interface RolePayload {
  name: string
  label: string
  /** Empty clears it. */
  description: string
  weight: number
}

export type RoleUpdatePayload = Omit<RolePayload, "name">

export interface AuditEntry {
  id: string
  /** Such as `role.created`; the server may add more. */
  action: string
  result: "allowed" | "denied"
  /** Missing once the account that did it is deleted. */
  actor?: { id: number; full_name: string; email: string }
  /** The absent department head whose lent permission the actor used. */
  acting_for?: { id: number; full_name: string; email: string }
  entity_type?: string
  entity_id?: string
  /** The name of the account or role it changed, while that exists. */
  target?: string
  metadata: Record<string, unknown>
  occurred_at: string
}

export interface AuditLog {
  logs: Array<AuditEntry>
  /** The API returns at most this many of the newest entries. */
  limit: number
}

export type GuidelineKind = "treatment" | "procedure"

export type GuidelineValidity = "upcoming" | "in_force" | "replaced"

export interface Guideline {
  id: number
  document_number: string
  title: string
  kind: GuidelineKind
  /** Dates are `YYYY-MM-DD`. */
  issued_on: string
  effective_on: string
  validity: GuidelineValidity
  /** Ids of the guidelines it replaces. */
  replaces: Array<number>
  /** Ids of the guidelines it amends. */
  amends: Array<number>
  /** The open revision, if any. Excluded blocks are not counted. */
  draft: {
    revision_id: number
    status: "draft" | "in_review" | "approved"
    blocks: number
    approved: number
    has_review_note: boolean
    submitted_at: string | null
    publishing: boolean
  } | null
  /** Search finds it, as long as it is in force. */
  published: boolean
}

export type RevisionStatus =
  "draft" | "in_review" | "approved" | "published" | "archived"

export interface GuidelineRevision {
  id: number
  guideline_file_id: number
  number: number
  status: RevisionStatus
  created_at: string
  created_by: string | null
  submitted_at: string | null
  submitted_by: string | null
  review_note: string | null
  review_requested_at: string | null
  review_requested_by: string | null
  blank_pages: Array<number>
  approved_at: string | null
  approved_by: string | null
  published_at: string | null
  /** Being prepared for search, in the background. */
  publishing: boolean
  publish_error: string | null
  chunks: number
  embedded_chunks: number
}

export interface GuidelineDetails {
  guideline: Guideline
  /** Newest first, without discarded ones. */
  revisions: Array<GuidelineRevision>
}

export interface OutlineSection {
  /** Index of the section it is in; a parent always comes first. */
  parent: number | null
  level: number
  kind: "front_matter" | "article" | "section" | "references" | "appendix"
  title: string
  first_page: number
  last_page: number
}

export interface OutlineChunk {
  /** Index of its section. */
  section: number
  heading: string
  content: string
  first_page: number
  last_page: number
  source_block_ids?: Array<string>
}

export interface OutlineQaIssue {
  code: string
  message: string
  page: number | null
  block_ids: Array<string>
}

export interface OutlineReport {
  blocking_errors: Array<OutlineQaIssue>
  warnings: Array<OutlineQaIssue>
  can_submit: boolean
  stats: {
    page_count: number
    extracted_pages: number
    missing_pages: number
    missing_page_numbers: Array<number>
    pending_blocks: number
    approved_blocks: number
    excluded_blocks: number
    searchable_blocks: number
    covered_blocks: number
    coverage_ratio: number
    stitched_paragraphs: number
    stitched_tables: number
    article_count: number
    chunk_count: number
    max_chunk_chars: number
  }
}

export interface GuidelineOutline {
  sections: Array<OutlineSection>
  chunks: Array<OutlineChunk>
  report: OutlineReport
  pending_blocks: number
  /** How many of the PDF's pages were never extracted. */
  missing_pages: number
  page_count: number
  blank_pages: Array<number>
}

export type DocumentStatus = "uploaded" | "processing" | "ready" | "failed"

/** A run of consecutive pages, both ends included. */
export interface PageRange {
  from: number
  to: number
}

/** A PDF uploaded on the web, and how far reading it has come. */
export interface PdfDocument {
  id: number
  original_name: string
  size_bytes: number
  page_count: number
  pages_done: number
  pages_read: Array<PageRange>
  /** The pages last asked for. */
  from_page: number | null
  to_page: number | null
  /** What the PDF says about itself; often empty. */
  pdf_title: string
  pdf_author: string
  pdf_creator: string
  pdf_created_at: string | null
  status: DocumentStatus
  error: string | null
  created_at: string
}

export interface DocumentPageText {
  page: number
  markdown: string
}
